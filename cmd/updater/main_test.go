// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestVersionOrdering(t *testing.T) {
	ordered := []string{
		"0.9.0", "0.10.0", "1.0.0-alpha", "1.0.0-alpha.1",
		"1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2",
		"1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.0+build.1",
	}
	for index := 1; index < len(ordered)-1; index++ {
		older, err := parseVersion(ordered[index-1])
		if err != nil {
			t.Fatal(err)
		}
		newer, err := parseVersion(ordered[index])
		if err != nil {
			t.Fatal(err)
		}
		if compareVersions(older, newer) >= 0 {
			t.Fatalf("expected %s < %s", ordered[index-1], ordered[index])
		}
	}
}

func TestVersionValidationAndLargeNumbers(t *testing.T) {
	invalid := []string{"1.2", "v1.2.3", "01.2.3", "1.2.3-01", "1.2.3+", "1.2.3-"}
	for _, text := range invalid {
		if _, err := parseVersion(text); err == nil {
			t.Errorf("parseVersion(%q) unexpectedly succeeded", text)
		}
	}
	large, err := parseVersion("999999999999999999999999.2.3")
	if err != nil {
		t.Fatalf("SemVer numbers must not overflow: %v", err)
	}
	smaller, _ := parseVersion("2.3.4")
	if compareVersions(large, smaller) <= 0 {
		t.Fatal("large major version compared incorrectly")
	}
}

func TestAPIHostIsNotAnAssetHost(t *testing.T) {
	if err := validateURL("https://api.github.com/some/asset", "", false); err == nil {
		t.Fatal("API host accepted for AppImage download")
	}
}

func TestAtomicPublishNeverOverwrites(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "download.part")
	target := filepath.Join(directory, "release.AppImage")
	if err := os.WriteFile(source, []byte("downloaded"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishNoReplace(source, target); err == nil {
		t.Fatal("publish replaced an existing target")
	}
	assertFileContents(t, target, "existing")
	assertFileContents(t, source, "downloaded")
}

type fixtureRoute struct {
	status  int
	headers map[string]string
	body    []byte
	serve   http.HandlerFunc
}

type updateFixture struct {
	server *httptest.Server

	mu       sync.Mutex
	routes   map[string]fixtureRoute
	requests []string
	before   func(string)
}

func newUpdateFixture(t *testing.T) *updateFixture {
	t.Helper()
	fixture := &updateFixture{routes: make(map[string]fixtureRoute)}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fixture.mu.Lock()
		fixture.requests = append(fixture.requests, request.URL.Path)
		route, found := fixture.routes[request.URL.Path]
		before := fixture.before
		fixture.mu.Unlock()
		if before != nil {
			before(request.URL.Path)
		}
		if !found {
			http.NotFound(writer, request)
			return
		}
		if route.serve != nil {
			route.serve(writer, request)
			return
		}
		for name, value := range route.headers {
			writer.Header().Set(name, value)
		}
		if writer.Header().Get("Content-Length") == "" {
			writer.Header().Set("Content-Length", strconv.Itoa(len(route.body)))
		}
		status := route.status
		if status == 0 {
			status = http.StatusOK
		}
		writer.WriteHeader(status)
		_, _ = writer.Write(route.body)
	}))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (fixture *updateFixture) repository() string {
	return fixture.server.URL + "/repos/test/repo"
}

func (fixture *updateFixture) addRoute(path string, route fixtureRoute) {
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	fixture.routes[path] = route
}

func (fixture *updateFixture) setRelease(version string, body []byte, assetName string, sums []byte, assetURL string, appimageSize int64) string {
	if assetName == "" {
		assetName = fmt.Sprintf("whale-library-%s-x86_64.AppImage", version)
	}
	if sums == nil {
		digest := sha256.Sum256(body)
		sums = []byte(fmt.Sprintf("%x  %s\n", digest, assetName))
	}
	if assetURL == "" {
		assetURL = fixture.server.URL + "/download/appimage"
	}
	if appimageSize == 0 {
		appimageSize = int64(len(body))
	}
	fixture.addRoute("/download/appimage", fixtureRoute{body: body})
	fixture.addRoute("/download/sums", fixtureRoute{body: sums})
	metadata := map[string]any{
		"tag_name": "v" + version,
		"assets": []map[string]any{
			{"name": "SHA256SUMS", "size": len(sums), "browser_download_url": fixture.server.URL + "/download/sums"},
			{"name": assetName, "size": appimageSize, "browser_download_url": assetURL},
		},
	}
	encoded, _ := json.Marshal(metadata)
	fixture.addRoute("/repos/test/repo/releases/latest", fixtureRoute{body: encoded})
	return assetName
}

func (fixture *updateFixture) requestPaths() []string {
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	return append([]string(nil), fixture.requests...)
}

func runFixtureUpdate(fixture *updateFixture, dist string) (string, error) {
	return runUpdate(context.Background(), dist, fixture.repository(), 5*time.Second, io.Discard)
}

func assertNoParts(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".part") {
			t.Fatalf("partial file remains: %s", entry.Name())
		}
	}
}

func assertFileContents(t *testing.T, path, expected string) {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != expected {
		t.Fatalf("%s contains %q, want %q", path, contents, expected)
	}
}

func TestDownloadInstallsVerifiedAppImageAndPreservesOldVersion(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	body := []byte("verified appimage bytes")
	assetName := fixture.setRelease("0.10.0", body, "", nil, "", 0)
	old := filepath.Join(dist, "whale-library-0.9.0-x86_64.AppImage")
	if err := os.WriteFile(old, []byte("old version"), 0o600); err != nil {
		t.Fatal(err)
	}

	installed, err := runFixtureUpdate(fixture, dist)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dist, assetName)
	if installed != target {
		t.Fatalf("installed path = %q, want %q", installed, target)
	}
	assertFileContents(t, target, string(body))
	assertFileContents(t, old, "old version")
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("installed mode = %o, want 755", info.Mode().Perm())
	}
	assertNoParts(t, dist)
}

func TestHashMismatchLeavesNoPartialFile(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	sums := []byte(fmt.Sprintf("%064d  whale-library-1.0.0-x86_64.AppImage\n", 0))
	fixture.setRelease("1.0.0", []byte("verified appimage bytes"), "", sums, "", 0)
	if _, err := runFixtureUpdate(fixture, dist); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch, got %v", err)
	}
	assertNoParts(t, dist)
}

func TestMalformedSHA256SumsIsRejected(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	fixture.setRelease("1.0.0", []byte("body"), "", []byte("not a checksum manifest\n"), "", 0)
	if _, err := runFixtureUpdate(fixture, dist); err == nil || !strings.Contains(err.Error(), "malformed SHA256SUMS") {
		t.Fatalf("expected malformed SHA256SUMS error, got %v", err)
	}
	assertNoParts(t, dist)
}

func TestWrongAppImageAssetNameIsRejected(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	fixture.setRelease("1.0.0", []byte("body"), "whale-library-1.0.0-x86_64.AppImage.evil", nil, "", 0)
	if _, err := runFixtureUpdate(fixture, dist); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("expected exact asset error, got %v", err)
	}
	assertNoParts(t, dist)
}

func TestMaliciousAssetURLsAreRejected(t *testing.T) {
	for _, assetURL := range []string{
		"file:///etc/passwd",
		"https://example.com/whale-library-1.0.0-x86_64.AppImage",
		"/download/%252e%252e/secret",
	} {
		t.Run(assetURL, func(t *testing.T) {
			fixture := newUpdateFixture(t)
			if strings.HasPrefix(assetURL, "/") {
				assetURL = fixture.server.URL + assetURL
			}
			dist := t.TempDir()
			fixture.setRelease("1.0.0", []byte("body"), "", nil, assetURL, 0)
			if _, err := runFixtureUpdate(fixture, dist); err == nil {
				t.Fatal("malicious asset URL was accepted")
			}
			assertNoParts(t, dist)
		})
	}
}

func TestRedirectToNonHTTPURLIsRejected(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	fixture.setRelease("1.0.0", []byte("body"), "", nil, "", 0)
	fixture.addRoute("/download/appimage", fixtureRoute{
		status: http.StatusFound, headers: map[string]string{"Location": "file:///etc/passwd"},
	})
	if _, err := runFixtureUpdate(fixture, dist); err == nil {
		t.Fatal("file redirect was accepted")
	}
	assertNoParts(t, dist)
}

func TestHTTPErrorLeavesDistUnchanged(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	fixture.addRoute("/repos/test/repo/releases/latest", fixtureRoute{status: 500, body: []byte("server error")})
	if _, err := runFixtureUpdate(fixture, dist); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected HTTP 500 error, got %v", err)
	}
	entries, err := os.ReadDir(dist)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("HTTP failure left files: %v", entries)
	}
}

func TestWrongAppImageSizeIsRejected(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	fixture.setRelease("1.0.0", []byte("body"), "", nil, "", 999)
	if _, err := runFixtureUpdate(fixture, dist); err == nil || !strings.Contains(err.Error(), "Content-Length") {
		t.Fatalf("expected Content-Length error, got %v", err)
	}
	assertNoParts(t, dist)
}

func TestShortAppImageLeavesNoPartialFile(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	body := []byte("short")
	fixture.setRelease("1.0.0", body, "", nil, "", int64(len(body)+5))
	fixture.addRoute("/download/appimage", fixtureRoute{
		body: body, headers: map[string]string{"Content-Length": strconv.Itoa(len(body) + 5)},
	})
	if _, err := runFixtureUpdate(fixture, dist); err == nil {
		t.Fatal("short download was accepted")
	}
	assertNoParts(t, dist)
}

func TestExistingDifferentFileIsNotOverwritten(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	assetName := fixture.setRelease("1.0.0", []byte("verified appimage bytes"), "", nil, "", 0)
	target := filepath.Join(dist, assetName)
	fixture.mu.Lock()
	fixture.before = func(path string) {
		if path == "/download/appimage" {
			_ = os.WriteFile(target, []byte("different existing content"), 0o600)
		}
	}
	fixture.mu.Unlock()
	if _, err := runFixtureUpdate(fixture, dist); err == nil || !strings.Contains(err.Error(), "different content") {
		t.Fatalf("expected different-content error, got %v", err)
	}
	assertFileContents(t, target, "different existing content")
	assertNoParts(t, dist)
}

func TestSameVersionVerifiesHashWithoutDownloadingAgain(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	assetName := fixture.setRelease("0.10.0", []byte("body"), "", nil, "", 0)
	existing := filepath.Join(dist, assetName)
	if err := os.WriteFile(existing, []byte("body"), 0o755); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	installed, err := runUpdate(context.Background(), dist, fixture.repository(), 5*time.Second, &output)
	if err != nil {
		t.Fatal(err)
	}
	if installed != "" || !strings.Contains(output.String(), "已安装并校验") {
		t.Fatalf("unexpected result %q, output %q", installed, output.String())
	}
	assertFileContents(t, existing, "body")
	paths := fixture.requestPaths()
	if len(paths) != 2 || paths[0] != "/repos/test/repo/releases/latest" || paths[1] != "/download/sums" {
		t.Fatalf("unexpected requests: %v", paths)
	}
}

func TestSameVersionRepairsMissingExecutableBit(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	assetName := fixture.setRelease("0.10.0", []byte("body"), "", nil, "", 0)
	existing := filepath.Join(dist, assetName)
	if err := os.WriteFile(existing, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runFixtureUpdate(fixture, dist); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(existing)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("matching AppImage remains non-executable: %v", info.Mode())
	}
	assertFileContents(t, existing, "body")
}

func TestNewestInstalledSkipsNonExecutableAppImage(t *testing.T) {
	dist := t.TempDir()
	newer := filepath.Join(dist, "whale-library-0.10.0-x86_64.AppImage")
	older := filepath.Join(dist, "whale-library-0.9.0-x86_64.AppImage")
	if err := os.WriteFile(newer, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(older, []byte("older"), 0o755); err != nil {
		t.Fatal(err)
	}
	selected, err := newestInstalled(dist)
	if err != nil {
		t.Fatal(err)
	}
	if selected != older {
		t.Fatalf("selected %q, want executable %q", selected, older)
	}
}

func TestSameVersionRejectsDifferentContent(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	assetName := fixture.setRelease("0.10.0", []byte("body"), "", nil, "", 0)
	existing := filepath.Join(dist, assetName)
	if err := os.WriteFile(existing, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runFixtureUpdate(fixture, dist); err == nil || !strings.Contains(err.Error(), "different content") {
		t.Fatalf("same-version corrupt file was accepted: %v", err)
	}
	assertFileContents(t, existing, "corrupt")
}

func TestTransientHTTPStatusIsRetried(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	assetName := fixture.setRelease("1.0.0", []byte("body"), "", nil, "", 0)
	route := fixture.routes["/repos/test/repo/releases/latest"]
	var requests atomic.Int32
	fixture.addRoute("/repos/test/repo/releases/latest", fixtureRoute{serve: func(writer http.ResponseWriter, request *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(writer, "temporary", http.StatusBadGateway)
			return
		}
		writer.Header().Set("Content-Length", strconv.Itoa(len(route.body)))
		_, _ = writer.Write(route.body)
	}})
	if _, err := runFixtureUpdate(fixture, dist); err != nil {
		t.Fatalf("transient response was not recovered: %v", err)
	}
	if requests.Load() != 2 {
		t.Fatalf("metadata requests=%d, want 2", requests.Load())
	}
	assertFileContents(t, filepath.Join(dist, assetName), "body")
}

func TestEOFBeforeResponseIsRetried(t *testing.T) {
	testConnectionDropRetry(t, false)
}

func TestConnectionResetIsRetried(t *testing.T) {
	testConnectionDropRetry(t, true)
}

func testConnectionDropRetry(t *testing.T, reset bool) {
	t.Helper()
	fixture := newUpdateFixture(t)
	fixture.setRelease("1.0.0", []byte("body"), "", nil, "", 0)
	route := fixture.routes["/repos/test/repo/releases/latest"]
	var requests atomic.Int32
	fixture.addRoute("/repos/test/repo/releases/latest", fixtureRoute{serve: func(writer http.ResponseWriter, request *http.Request) {
		if requests.Add(1) == 1 {
			connection, _, err := http.NewResponseController(writer).Hijack()
			if err != nil {
				t.Errorf("hijack test connection: %v", err)
				return
			}
			if reset {
				if tcp, ok := connection.(*net.TCPConn); ok {
					_ = tcp.SetLinger(0)
				}
			}
			_ = connection.Close()
			return
		}
		writer.Header().Set("Content-Length", strconv.Itoa(len(route.body)))
		_, _ = writer.Write(route.body)
	}})
	if _, err := runFixtureUpdate(fixture, t.TempDir()); err != nil {
		t.Fatalf("connection drop reset=%t was not recovered: %v", reset, err)
	}
	if requests.Load() != 2 {
		t.Fatalf("metadata requests=%d, want 2", requests.Load())
	}
}

func TestPermanentHTTPStatusIsNotRetried(t *testing.T) {
	fixture := newUpdateFixture(t)
	var requests atomic.Int32
	fixture.addRoute("/repos/test/repo/releases/latest", fixtureRoute{serve: func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		http.Error(writer, "missing", http.StatusNotFound)
	}})
	if _, err := runFixtureUpdate(fixture, t.TempDir()); err == nil {
		t.Fatal("404 unexpectedly succeeded")
	}
	if requests.Load() != 1 {
		t.Fatalf("404 requests=%d, want 1", requests.Load())
	}
}

func TestCancellationLeavesNoPartialFile(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	body := []byte("verified appimage bytes")
	fixture.setRelease("1.0.0", body, "", nil, "", 0)
	started := make(chan struct{})
	fixture.addRoute("/download/appimage", fixtureRoute{serve: func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Length", strconv.Itoa(len(body)))
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write(body[:1])
		writer.(http.Flusher).Flush()
		close(started)
		<-request.Context().Done()
	}})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := runUpdate(ctx, dist, fixture.repository(), 10*time.Second, io.Discard)
		done <- err
	}()
	select {
	case <-started:
		cancel()
	case <-time.After(5 * time.Second):
		t.Fatal("download did not start")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled update succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled update did not return")
	}
	assertNoParts(t, dist)
}

func TestTimeoutLeavesNoPartialFile(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	body := []byte("verified appimage bytes")
	fixture.setRelease("1.0.0", body, "", nil, "", 0)
	fixture.addRoute("/download/appimage", fixtureRoute{serve: func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Length", strconv.Itoa(len(body)))
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write(body[:1])
		writer.(http.Flusher).Flush()
		<-request.Context().Done()
	}})
	started := time.Now()
	_, err := runUpdate(context.Background(), dist, fixture.repository(), 100*time.Millisecond, io.Discard)
	if err == nil {
		t.Fatal("timed-out update succeeded")
	}
	if time.Since(started) > 5*time.Second {
		t.Fatalf("timeout took too long: %v", time.Since(started))
	}
	assertNoParts(t, dist)
}

func TestLoopbackFixtureNeverUsesProxy(t *testing.T) {
	var proxyRequests atomic.Int64
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		proxyRequests.Add(1)
		http.Error(writer, "proxy must not be used", http.StatusBadGateway)
	}))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	fixture.setRelease("1.0.0", []byte("body"), "", nil, "", 0)
	if _, err := runFixtureUpdate(fixture, dist); err != nil {
		t.Fatal(err)
	}
	if proxyRequests.Load() != 0 {
		t.Fatalf("loopback fixture sent %d requests to proxy", proxyRequests.Load())
	}
}

func TestProxyEnvironmentHelper(t *testing.T) {
	if os.Getenv("WHALE_UPDATER_PROXY_HELPER") != "1" {
		return
	}
	request := &http.Request{URL: mustParseURL("https://api.github.com/repos/o/r/releases/latest")}
	proxyURL, err := newTransport("").Proxy(request)
	if err != nil {
		t.Fatal(err)
	}
	if proxyURL == nil {
		t.Fatal("HTTPS_PROXY was not used")
	}
	fmt.Fprintln(os.Stdout, proxyURL.String())
}

func mustParseURL(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestRemoteTransportUsesStandardProxyEnvironment(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestProxyEnvironmentHelper$")
	command.Env = []string{
		"WHALE_UPDATER_PROXY_HELPER=1",
		"HTTPS_PROXY=http://proxy.example:1234",
		"NO_PROXY=",
	}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("proxy helper failed: %v: %s", err, output)
	}
	firstLine := strings.Split(string(output), "\n")[0]
	if firstLine != "http://proxy.example:1234" {
		t.Fatalf("proxy output = %q", output)
	}
}

func TestNewestInstalledUsesSemVer(t *testing.T) {
	dist := t.TempDir()
	for _, name := range []string{
		"whale-library-0.9.0-x86_64.AppImage",
		"whale-library-0.10.0-x86_64.AppImage",
		"whale-library-invalid-x86_64.AppImage",
	} {
		if err := os.WriteFile(filepath.Join(dist, name), []byte(name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dist, "whale-library-0.9.0-x86_64.AppImage"), filepath.Join(dist, "whale-library-9.0.0-x86_64.AppImage")); err != nil {
		t.Fatal(err)
	}
	newest, err := newestInstalled(dist)
	if err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join(dist, "whale-library-0.10.0-x86_64.AppImage")
	if newest != expected || !filepath.IsAbs(newest) {
		t.Fatalf("newest = %q, want absolute %q", newest, expected)
	}
}

func TestNewestInstalledEmptyAndCLIAreOffline(t *testing.T) {
	dist := t.TempDir()
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		http.Error(writer, "must not be called", 500)
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"--newest-installed", dist, "--repository", server.URL}, &stdout, &stderr)
	if status != 0 || stdout.String() != "" || stderr.String() != "" {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	if requests.Load() != 0 {
		t.Fatalf("newest-installed made %d network requests", requests.Load())
	}
	for _, name := range []string{
		"whale-library-0.9.0-x86_64.AppImage",
		"whale-library-0.10.0-x86_64.AppImage",
	} {
		if err := os.WriteFile(filepath.Join(dist, name), []byte(name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stdout.Reset()
	stderr.Reset()
	status = run(context.Background(), []string{"--newest-installed", dist, "--repository", server.URL}, &stdout, &stderr)
	expected := filepath.Join(dist, "whale-library-0.10.0-x86_64.AppImage") + "\n"
	if status != 0 || stdout.String() != expected || stderr.String() != "" {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	if requests.Load() != 0 {
		t.Fatalf("nonempty newest-installed made %d network requests", requests.Load())
	}
}

func TestCLIUpdateAcceptsAllFlags(t *testing.T) {
	fixture := newUpdateFixture(t)
	dist := t.TempDir()
	assetName := fixture.setRelease("2.3.4", []byte("body"), "", nil, "", 0)
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{
		"--dist-dir", dist, "--repository", fixture.repository(), "--timeout", "5s",
	}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	assertFileContents(t, filepath.Join(dist, assetName), "body")
	if !strings.Contains(stdout.String(), "更新完成") {
		t.Fatalf("stdout=%q", stdout.String())
	}
}

func TestCLIRejectsMissingDistAndInvalidTimeout(t *testing.T) {
	for _, arguments := range [][]string{{}, {"--dist-dir", t.TempDir(), "--timeout", "0s"}} {
		var stdout, stderr bytes.Buffer
		if status := run(context.Background(), arguments, &stdout, &stderr); status != 2 {
			t.Fatalf("arguments %v: status=%d, stderr=%q", arguments, status, stderr.String())
		}
	}
}

func TestCLICheckVersionIsOffline(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), []string{"--check-version"}, &stdout, &stderr)
	if status != 0 || strings.TrimSpace(stdout.String()) != buildVersion {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
	if _, err := parseVersion(buildVersion); err != nil {
		t.Fatalf("build version is not SemVer: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if status := run(context.Background(), []string{"--check-version", "--newest-installed", t.TempDir()}, &stdout, &stderr); status != 2 {
		t.Fatalf("combined mode status=%d, want 2", status)
	}
}
