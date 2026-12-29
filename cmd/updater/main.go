// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

// Command whale-library-update explicitly installs a verified AppImage release.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	buildVersion      = "1.0.0"
	defaultRepository = "dsh-bot-big-blue-whale/whale-library"
	maxMetadataBytes  = 4 * 1024 * 1024
	maxChecksumBytes  = 1024 * 1024
	copyBufferSize    = 1024 * 1024
	maxUpdateAttempts = 3
)

var (
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	assetPattern      = regexp.MustCompile(`^whale-library-(.+)-x86_64\.AppImage$`)
	semverPattern     = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-((?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
	shaLinePattern    = regexp.MustCompile(`^([0-9A-Fa-f]{64}) ([ *])([^/\\\x00]+)$`)
	githubAssetHosts  = map[string]bool{
		"github.com":                           true,
		"objects.githubusercontent.com":        true,
		"release-assets.githubusercontent.com": true,
	}
)

type version struct {
	major      string
	minor      string
	patch      string
	prerelease []string
}

func parseVersion(text string) (version, error) {
	matches := semverPattern.FindStringSubmatch(text)
	if matches == nil {
		return version{}, fmt.Errorf("invalid semantic version: %q", text)
	}
	parsed := version{major: matches[1], minor: matches[2], patch: matches[3]}
	if matches[4] != "" {
		parsed.prerelease = strings.Split(matches[4], ".")
	}
	return parsed, nil
}

func compareNumericIdentifiers(left, right string) int {
	if len(left) < len(right) {
		return -1
	}
	if len(left) > len(right) {
		return 1
	}
	return strings.Compare(left, right)
}

func numericIdentifier(identifier string) bool {
	for _, character := range []byte(identifier) {
		if character < '0' || character > '9' {
			return false
		}
	}
	return identifier != ""
}

func compareVersions(left, right version) int {
	for _, pair := range [][2]string{{left.major, right.major}, {left.minor, right.minor}, {left.patch, right.patch}} {
		if result := compareNumericIdentifiers(pair[0], pair[1]); result != 0 {
			return result
		}
	}
	if len(left.prerelease) == 0 || len(right.prerelease) == 0 {
		switch {
		case len(left.prerelease) == 0 && len(right.prerelease) != 0:
			return 1
		case len(left.prerelease) != 0 && len(right.prerelease) == 0:
			return -1
		default:
			return 0
		}
	}
	for index := 0; index < len(left.prerelease) && index < len(right.prerelease); index++ {
		leftIdentifier, rightIdentifier := left.prerelease[index], right.prerelease[index]
		leftNumeric, rightNumeric := numericIdentifier(leftIdentifier), numericIdentifier(rightIdentifier)
		switch {
		case leftNumeric && rightNumeric:
			if result := compareNumericIdentifiers(leftIdentifier, rightIdentifier); result != 0 {
				return result
			}
		case leftNumeric:
			return -1
		case rightNumeric:
			return 1
		default:
			if result := strings.Compare(leftIdentifier, rightIdentifier); result != 0 {
				return result
			}
		}
	}
	switch {
	case len(left.prerelease) < len(right.prerelease):
		return -1
	case len(left.prerelease) > len(right.prerelease):
		return 1
	default:
		return 0
	}
}

func loopbackHost(hostname string) bool {
	if strings.EqualFold(hostname, "localhost") {
		return true
	}
	address := net.ParseIP(hostname)
	return address != nil && address.IsLoopback()
}

func safeURLPath(path string) bool {
	decoded := path
	stable := false
	for range 16 {
		expanded, err := url.PathUnescape(decoded)
		if err != nil || !utf8.ValidString(expanded) {
			return false
		}
		if expanded == decoded {
			stable = true
			break
		}
		decoded = expanded
	}
	if !stable || strings.Contains(decoded, "\x00") || strings.Contains(decoded, "\\") {
		return false
	}
	for _, segment := range strings.Split(decoded, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func validateURL(rawURL, localOrigin string, allowAPI bool) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", rawURL, err)
	}
	if parsed.User != nil || parsed.Fragment != "" {
		return fmt.Errorf("unsafe URL: %q", rawURL)
	}
	if !safeURLPath(parsed.EscapedPath()) {
		return fmt.Errorf("unsafe URL path: %q", rawURL)
	}
	origin := parsed.Scheme + "://" + parsed.Host
	if localOrigin != "" && origin == localOrigin {
		if parsed.Scheme != "http" || !loopbackHost(parsed.Hostname()) {
			return fmt.Errorf("invalid local test URL: %q", rawURL)
		}
		return nil
	}
	hostname := strings.ToLower(parsed.Hostname())
	if parsed.Scheme != "https" || (!githubAssetHosts[hostname] && !(allowAPI && hostname == "api.github.com")) {
		return fmt.Errorf("download URL is not an approved GitHub HTTPS URL: %q", rawURL)
	}
	return nil
}

func releaseAPIURL(repository string) (string, string, error) {
	if repositoryPattern.MatchString(repository) {
		return "https://api.github.com/repos/" + repository + "/releases/latest", "", nil
	}
	parsed, err := url.Parse(repository)
	if err != nil {
		return "", "", fmt.Errorf("invalid repository URL: %w", err)
	}
	trimmedPath := strings.TrimRight(parsed.Path, "/")
	if parsed.Scheme == "http" && loopbackHost(parsed.Hostname()) && parsed.User == nil &&
		parsed.RawQuery == "" && !parsed.ForceQuery && parsed.Fragment == "" && trimmedPath != "" &&
		safeURLPath(parsed.EscapedPath()) {
		return strings.TrimRight(repository, "/") + "/releases/latest", parsed.Scheme + "://" + parsed.Host, nil
	}
	return "", "", fmt.Errorf("repository must be owner/name or an explicit loopback HTTP fixture URL")
}

func newTransport(localOrigin string) *http.Transport {
	transport, ok := http.DefaultTransport.(*http.Transport)
	var result *http.Transport
	if ok {
		result = transport.Clone()
	} else {
		result = &http.Transport{}
	}
	result.Proxy = http.ProxyFromEnvironment
	result.DisableCompression = true
	if localOrigin != "" {
		result.Proxy = nil
	}
	return result
}

type closeIdleBody struct {
	io.ReadCloser
	transport *http.Transport
}

func (body *closeIdleBody) Close() error {
	err := body.ReadCloser.Close()
	body.transport.CloseIdleConnections()
	return err
}

func openURL(ctx context.Context, rawURL, localOrigin string, allowAPI bool, timeout time.Duration) (*http.Response, error) {
	if err := validateURL(rawURL, localOrigin, allowAPI); err != nil {
		return nil, err
	}
	transport := newTransport(localOrigin)
	client := &http.Client{Transport: transport, Timeout: timeout}
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("too many redirects")
		}
		if err := validateURL(request.URL.String(), localOrigin, allowAPI); err != nil {
			return fmt.Errorf("unsafe redirect: %w", err)
		}
		return nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		transport.CloseIdleConnections()
		return nil, fmt.Errorf("create request: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "whale-library-update")
	response, err := client.Do(request)
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		transport.CloseIdleConnections()
		return nil, fmt.Errorf("request failed: %w", err)
	}
	response.Body = &closeIdleBody{ReadCloser: response.Body, transport: transport}
	if err := validateURL(response.Request.URL.String(), localOrigin, allowAPI); err != nil {
		_ = response.Body.Close()
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_ = response.Body.Close()
		return nil, &httpStatusError{status: response.StatusCode, rawURL: rawURL}
	}
	return response, nil
}

type httpStatusError struct {
	status int
	rawURL string
}

func (err *httpStatusError) Error() string {
	return fmt.Sprintf("HTTP status %d for %s", err.status, err.rawURL)
}

type temporaryUpdateError struct{ err error }

func (err *temporaryUpdateError) Error() string { return err.err.Error() }
func (err *temporaryUpdateError) Unwrap() error { return err.err }

func transientUpdateError(err error) bool {
	if err == nil {
		return false
	}
	var statusError *httpStatusError
	if errors.As(err, &statusError) {
		return statusError.status == http.StatusRequestTimeout || statusError.status == http.StatusTooManyRequests || statusError.status >= 500
	}
	var temporary *temporaryUpdateError
	if errors.As(err, &temporary) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) {
		return true
	}
	var networkError net.Error
	if errors.As(err, &networkError) && (networkError.Timeout() || networkError.Temporary()) {
		return true
	}
	var urlError *url.Error
	return errors.As(err, &urlError) && strings.Contains(strings.ToLower(urlError.Err.Error()), "bad gateway")
}

func readResponse(response *http.Response, maximum int64, expectedSize int64) ([]byte, error) {
	if expectedSize >= 0 && response.ContentLength != expectedSize {
		return nil, fmt.Errorf("response Content-Length does not match release metadata")
	}
	if response.ContentLength > maximum {
		return nil, fmt.Errorf("response is larger than expected")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maximum+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if int64(len(data)) > maximum || (expectedSize >= 0 && int64(len(data)) != expectedSize) {
		return nil, fmt.Errorf("response size does not match release metadata")
	}
	return data, nil
}

type assetMetadata struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type releaseMetadata struct {
	TagName string          `json:"tag_name"`
	Assets  []assetMetadata `json:"assets"`
}

type releaseAsset struct {
	name string
	size int64
	url  string
}

type release struct {
	version     version
	versionText string
	appImage    releaseAsset
	checksums   releaseAsset
}

func findReleaseAsset(metadata releaseMetadata, name string) (releaseAsset, error) {
	var matches []assetMetadata
	for _, asset := range metadata.Assets {
		if asset.Name == name {
			matches = append(matches, asset)
		}
	}
	if len(matches) != 1 {
		return releaseAsset{}, fmt.Errorf("release must contain exactly one %q asset", name)
	}
	asset := matches[0]
	if asset.Size <= 0 || asset.BrowserDownloadURL == "" {
		return releaseAsset{}, fmt.Errorf("invalid release metadata for %q", name)
	}
	return releaseAsset{name: asset.Name, size: asset.Size, url: asset.BrowserDownloadURL}, nil
}

func fetchRelease(ctx context.Context, repository string, timeout time.Duration) (release, string, error) {
	apiURL, localOrigin, err := releaseAPIURL(repository)
	if err != nil {
		return release{}, "", err
	}
	response, err := openURL(ctx, apiURL, localOrigin, true, timeout)
	if err != nil {
		return release{}, "", err
	}
	payload, readErr := readResponse(response, maxMetadataBytes, -1)
	closeErr := response.Body.Close()
	if readErr != nil {
		return release{}, "", readErr
	}
	if closeErr != nil {
		return release{}, "", fmt.Errorf("close release metadata: %w", closeErr)
	}
	var metadata releaseMetadata
	if err := json.Unmarshal(payload, &metadata); err != nil {
		return release{}, "", fmt.Errorf("release metadata is not valid JSON: %w", err)
	}
	versionText := strings.TrimPrefix(metadata.TagName, "v")
	parsedVersion, err := parseVersion(versionText)
	if err != nil {
		return release{}, "", err
	}
	appImageName := "whale-library-" + versionText + "-x86_64.AppImage"
	appImage, err := findReleaseAsset(metadata, appImageName)
	if err != nil {
		return release{}, "", err
	}
	checksums, err := findReleaseAsset(metadata, "SHA256SUMS")
	if err != nil {
		return release{}, "", err
	}
	for _, asset := range []releaseAsset{appImage, checksums} {
		if err := validateURL(asset.url, localOrigin, false); err != nil {
			return release{}, "", err
		}
	}
	if checksums.size > maxChecksumBytes {
		return release{}, "", fmt.Errorf("SHA256SUMS is unreasonably large")
	}
	return release{version: parsedVersion, versionText: versionText, appImage: appImage, checksums: checksums}, localOrigin, nil
}

func parseSHA256Sums(data []byte, expectedName string) (string, error) {
	if !utf8.Valid(data) {
		return "", fmt.Errorf("SHA256SUMS is not UTF-8")
	}
	entries := make(map[string]string)
	text := string(data)
	var lines []string
	if text != "" {
		lines = strings.Split(text, "\n")
		if lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
	}
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		matches := shaLinePattern.FindStringSubmatch(line)
		if matches == nil || matches[3] == "." || matches[3] == ".." {
			return "", fmt.Errorf("malformed SHA256SUMS line: %q", line)
		}
		name, digest := matches[3], strings.ToLower(matches[1])
		if _, exists := entries[name]; exists {
			return "", fmt.Errorf("duplicate SHA256SUMS entry: %q", name)
		}
		entries[name] = digest
	}
	digest, found := entries[expectedName]
	if !found {
		return "", fmt.Errorf("SHA256SUMS has no entry for %q", expectedName)
	}
	return digest, nil
}

func newestInstalled(distDir string) (string, error) {
	absoluteDir, err := filepath.Abs(distDir)
	if err != nil {
		return "", fmt.Errorf("resolve dist directory: %w", err)
	}
	entries, err := os.ReadDir(absoluteDir)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read dist directory: %w", err)
	}
	var newest version
	var newestPath string
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		matches := assetPattern.FindStringSubmatch(entry.Name())
		if matches == nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return "", fmt.Errorf("inspect %s: %w", entry.Name(), err)
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0o100 == 0 {
			continue
		}
		parsed, err := parseVersion(matches[1])
		if err != nil {
			continue
		}
		if newestPath == "" || compareVersions(parsed, newest) > 0 ||
			(compareVersions(parsed, newest) == 0 && entry.Name() > filepath.Base(newestPath)) {
			newest, newestPath = parsed, filepath.Join(absoluteDir, entry.Name())
		}
	}
	return newestPath, nil
}

func inspectTarget(target string, expectedSize int64, expectedDigest string) (bool, bool, error) {
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true, false, fmt.Errorf("refusing to replace symbolic link: %s", target)
	}
	if !info.Mode().IsRegular() {
		return true, false, nil
	}
	fd, err := syscall.Open(target, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return true, false, fmt.Errorf("open existing AppImage without following links: %w", err)
	}
	file := os.NewFile(uintptr(fd), target)
	defer file.Close()
	openedInfo, err := file.Stat()
	if err != nil {
		return true, false, err
	}
	if !openedInfo.Mode().IsRegular() {
		return true, false, nil
	}
	digest := sha256.New()
	actualSize, err := io.CopyBuffer(digest, file, make([]byte, copyBufferSize))
	if err != nil {
		return true, false, err
	}
	actualDigest := fmt.Sprintf("%x", digest.Sum(nil))
	matches := actualSize == expectedSize && actualDigest == expectedDigest
	if matches && openedInfo.Mode().Perm()&0o100 == 0 {
		if err := file.Chmod(0o755); err != nil {
			return true, false, fmt.Errorf("restore executable permission: %w", err)
		}
		if err := file.Sync(); err != nil {
			return true, false, fmt.Errorf("persist executable permission: %w", err)
		}
	}
	return true, matches, nil
}

func publishNoReplace(source, target string) error {
	if err := os.Link(source, target); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("existing file appeared during installation: %s", target)
		}
		return fmt.Errorf("atomically publish %s: %w", target, err)
	}
	return nil
}

func updateOnce(ctx context.Context, distDir, repository string, timeout time.Duration, stdout io.Writer) (installedPath string, resultErr error) {
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return "", fmt.Errorf("create dist directory: %w", err)
	}
	latest, localOrigin, err := fetchRelease(ctx, repository, timeout)
	if err != nil {
		return "", err
	}
	newestPath, err := newestInstalled(distDir)
	if err != nil {
		return "", err
	}

	response, err := openURL(ctx, latest.checksums.url, localOrigin, false, timeout)
	if err != nil {
		return "", err
	}
	checksumData, readErr := readResponse(response, maxChecksumBytes, latest.checksums.size)
	closeErr := response.Body.Close()
	if readErr != nil {
		return "", readErr
	}
	if closeErr != nil {
		return "", fmt.Errorf("close SHA256SUMS: %w", closeErr)
	}
	expectedDigest, err := parseSHA256Sums(checksumData, latest.appImage.name)
	if err != nil {
		return "", err
	}
	target := filepath.Join(distDir, latest.appImage.name)
	exists, matches, err := inspectTarget(target, latest.appImage.size, expectedDigest)
	if err != nil {
		return "", err
	}
	if exists {
		if !matches {
			return "", fmt.Errorf("existing file has different content: %s", target)
		}
		fmt.Fprintf(stdout, "已安装并校验：%s\n", latest.appImage.name)
		return "", nil
	}
	if newestPath != "" {
		matches := assetPattern.FindStringSubmatch(filepath.Base(newestPath))
		newest, _ := parseVersion(matches[1])
		if compareVersions(latest.version, newest) < 0 {
			fmt.Fprintf(stdout, "已安装更高版本：%s\n", filepath.Base(newestPath))
			return "", nil
		}
	}

	var temporary *os.File
	var temporaryName string
	defer func() {
		if temporary != nil {
			if err := temporary.Close(); resultErr == nil && err != nil {
				installedPath, resultErr = "", fmt.Errorf("close temporary download: %w", err)
			}
		}
		if temporaryName != "" {
			if err := os.Remove(temporaryName); err != nil && !errors.Is(err, os.ErrNotExist) && resultErr == nil {
				installedPath, resultErr = "", fmt.Errorf("remove temporary download: %w", err)
			}
		}
	}()

	response, err = openURL(ctx, latest.appImage.url, localOrigin, false, timeout)
	if err != nil {
		return "", err
	}
	var digest hash.Hash = sha256.New()
	err = func() error {
		defer response.Body.Close()
		if response.ContentLength != latest.appImage.size {
			return fmt.Errorf("AppImage Content-Length does not match release metadata")
		}
		temporary, err = os.CreateTemp(distDir, "."+latest.appImage.name+"-*.part")
		if err != nil {
			return fmt.Errorf("create temporary download: %w", err)
		}
		temporaryName = temporary.Name()
		written, copyErr := io.CopyBuffer(
			io.MultiWriter(temporary, digest),
			io.LimitReader(response.Body, latest.appImage.size+1),
			make([]byte, copyBufferSize),
		)
		if copyErr != nil {
			return fmt.Errorf("download AppImage: %w", copyErr)
		}
		if written > latest.appImage.size {
			return fmt.Errorf("AppImage is larger than release metadata")
		}
		if written != latest.appImage.size {
			return &temporaryUpdateError{err: fmt.Errorf("AppImage ended before the expected size")}
		}
		if fmt.Sprintf("%x", digest.Sum(nil)) != expectedDigest {
			return fmt.Errorf("AppImage SHA-256 mismatch")
		}
		if err := temporary.Chmod(0o755); err != nil {
			return fmt.Errorf("set AppImage permissions: %w", err)
		}
		if err := temporary.Sync(); err != nil {
			return fmt.Errorf("fsync AppImage: %w", err)
		}
		if err := temporary.Close(); err != nil {
			return fmt.Errorf("close AppImage: %w", err)
		}
		temporary = nil
		return nil
	}()
	if err != nil {
		return "", err
	}
	exists, matches, err = inspectTarget(target, latest.appImage.size, expectedDigest)
	if err != nil {
		return "", err
	}
	if exists {
		if !matches {
			return "", fmt.Errorf("existing file has different content: %s", target)
		}
		fmt.Fprintf(stdout, "已安装并校验：%s\n", latest.appImage.name)
		return "", nil
	}
	if err := publishNoReplace(temporaryName, target); err != nil {
		return "", err
	}
	if err := syncDirectory(distDir); err != nil {
		return "", fmt.Errorf("sync dist directory: %w", err)
	}
	fmt.Fprintf(stdout, "更新完成：%s\n", target)
	return target, nil
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	syncErr := directory.Sync()
	closeErr := directory.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func runUpdate(ctx context.Context, distDir, repository string, timeout time.Duration, stdout io.Writer) (string, error) {
	for attempt := 1; ; attempt++ {
		installedPath, err := updateOnce(ctx, distDir, repository, timeout, stdout)
		if err == nil || attempt >= maxUpdateAttempts || ctx.Err() != nil || !transientUpdateError(err) {
			return installedPath, err
		}
		fmt.Fprintf(stdout, "临时网络故障，准备重试（%d/%d）……\n", attempt, maxUpdateAttempts-1)
		timer := time.NewTimer(time.Duration(attempt) * 200 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return "", ctx.Err()
		case <-timer.C:
		}
	}
}

func run(ctx context.Context, arguments []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("whale-library-update", flag.ContinueOnError)
	flags.SetOutput(stderr)
	distDir := flags.String("dist-dir", "", "AppImage 安装目录")
	repository := flags.String("repository", defaultRepository, "owner/name，或本地 loopback 测试仓库 URL")
	timeout := flags.Duration("timeout", 15*time.Minute, "每次 HTTP 请求的总超时时间（含大文件下载）")
	newestDir := flags.String("newest-installed", "", "只扫描目录并输出最新 AppImage 的绝对路径，不联网")
	checkVersion := flags.Bool("check-version", false, "只输出更新器语义化版本，不联网")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "用法: whale-library-update --dist-dir DIR [--repository owner/name] [--timeout 15m]")
		fmt.Fprintln(stderr, "      whale-library-update --newest-installed DIR")
		fmt.Fprintln(stderr, "      whale-library-update --check-version")
		flags.PrintDefaults()
	}
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "更新失败：不接受位置参数 %q\n", flags.Args())
		return 2
	}
	if *checkVersion {
		if *distDir != "" || *newestDir != "" {
			fmt.Fprintln(stderr, "--check-version 只能单独使用")
			return 2
		}
		fmt.Fprintln(stdout, buildVersion)
		return 0
	}
	if *newestDir != "" {
		path, err := newestInstalled(*newestDir)
		if err != nil {
			fmt.Fprintf(stderr, "扫描失败：%v\n", err)
			return 1
		}
		if path != "" {
			fmt.Fprintln(stdout, path)
		}
		return 0
	}
	if *distDir == "" {
		flags.Usage()
		fmt.Fprintln(stderr, "更新失败：必须提供 --dist-dir DIR")
		return 2
	}
	if *timeout <= 0 {
		fmt.Fprintln(stderr, "更新失败：--timeout 必须大于 0")
		return 2
	}
	if _, err := runUpdate(ctx, *distDir, *repository, *timeout, stdout); err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			fmt.Fprintln(stderr, "更新已取消。")
			return 130
		}
		fmt.Fprintf(stderr, "更新失败：%v\n", err)
		return 1
	}
	return 0
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}
