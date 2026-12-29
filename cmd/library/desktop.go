// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

//go:build desktop

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/unix"
	"whale/library/internal/appconfig"
	"whale/library/internal/catalog"
)

type catalogHub struct {
	mu   sync.RWMutex
	cat  *catalog.Catalog
	root string
}

func (h *catalogHub) replace(cat *catalog.Catalog, root string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.cat
	h.cat, h.root = cat, root
	if old != nil {
		_ = old.Close()
	}
}

func (h *catalogHub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cat != nil {
		_ = h.cat.Close()
		h.cat = nil
	}
}

func (h *catalogHub) Search(ctx context.Context, q string, limit, offset int) (catalog.SearchResult, error) {
	return h.SearchInCategory(ctx, q, "", limit, offset)
}
func (h *catalogHub) SearchInCategory(ctx context.Context, q, category string, limit, offset int) (catalog.SearchResult, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.cat == nil {
		return catalog.SearchResult{}, appconfig.ErrLibraryRequired
	}
	return h.cat.SearchInCategory(ctx, q, category, limit, offset)
}
func (h *catalogHub) Categories(ctx context.Context) (catalog.CategoryResult, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.cat == nil {
		return catalog.CategoryResult{}, appconfig.ErrLibraryRequired
	}
	return h.cat.Categories(ctx)
}
func (h *catalogHub) OpenBook(ctx context.Context, id string) (catalog.BookFile, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.cat == nil {
		return catalog.BookFile{}, appconfig.ErrLibraryRequired
	}
	return h.cat.OpenBook(ctx, id)
}
func (h *catalogHub) status() (string, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.root, h.cat != nil
}

type SaveResult struct {
	Status  string `json:"status"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message,omitempty"`
}

type LibraryStatus struct {
	Ready   bool   `json:"ready"`
	Root    string `json:"root,omitempty"`
	Message string `json:"message,omitempty"`
}

type DesktopApp struct {
	ctx          context.Context
	hub          *catalogHub
	startupError string
}

func (a *DesktopApp) startup(ctx context.Context) { a.ctx = ctx }
func (a *DesktopApp) Quit()                       { wailsruntime.Quit(a.ctx) }
func (a *DesktopApp) LibraryStatus() LibraryStatus {
	root, ready := a.hub.status()
	return LibraryStatus{Ready: ready, Root: root, Message: a.startupError}
}
func (a *DesktopApp) ChooseLibrary() LibraryStatus {
	directory, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{Title: "选择馆藏根目录"})
	if err != nil {
		return LibraryStatus{Message: "无法打开目录选择框"}
	}
	if directory == "" {
		return a.LibraryStatus()
	}
	cfg, err := appconfig.Load()
	if err != nil {
		cfg = appconfig.Defaults()
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return LibraryStatus{Message: err.Error()}
	}
	cfg.LibraryDir = filepath.Clean(absolute)
	resolved, err := cfg.CatalogConfig()
	if err != nil {
		return LibraryStatus{Message: err.Error()}
	}
	cat := catalog.New(resolved)
	if err := cat.Refresh(a.ctx); err != nil {
		_ = cat.Close()
		return LibraryStatus{Root: directory, Message: "无法建立索引，请确认目录内有管理/藏书文件清单.list 和编目 TSV"}
	}
	if err := appconfig.Save(cfg); err != nil {
		_ = cat.Close()
		return LibraryStatus{Root: directory, Message: "保存用户配置失败：" + err.Error()}
	}
	a.hub.replace(cat, cfg.LibraryDir)
	a.startupError = ""
	return LibraryStatus{Ready: true, Root: cfg.LibraryDir}
}

func (a *DesktopApp) SaveBook(id string) SaveResult {
	book, err := a.hub.OpenBook(a.ctx, id)
	if err != nil {
		return SaveResult{Status: "error", Message: "请先选择馆藏，或确认文件仍在馆藏目录内"}
	}
	defer book.File.Close()
	home, _ := os.UserHomeDir()
	destination, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title: "保存电子书", DefaultDirectory: home, DefaultFilename: book.Name,
	})
	if err != nil {
		return SaveResult{Status: "error", Message: "无法打开保存对话框"}
	}
	if destination == "" {
		return SaveResult{Status: "cancelled"}
	}
	if err := copyAtomicContext(a.ctx, book.File, destination); err != nil {
		return SaveResult{Status: "error", Message: "保存失败；不会覆盖已有文件，请换一个文件名"}
	}
	return SaveResult{Status: "saved", Path: destination}
}

func copyAtomic(input io.Reader, destination string) error {
	return copyAtomicContext(context.Background(), input, destination)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	default:
		return r.r.Read(p)
	}
}

func copyAtomicContext(ctx context.Context, input io.Reader, destination string) error {
	base := filepath.Base(destination)
	if destination == "" || base == "." || base == ".." || base == string(filepath.Separator) {
		return os.ErrInvalid
	}
	dir, err := unix.Open(filepath.Dir(destination), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	var output *os.File
	temporary := ""
	random := make([]byte, 12)
	for range 100 {
		if _, err := rand.Read(random); err != nil {
			return err
		}
		temporary = ".whale-library-" + hex.EncodeToString(random) + ".part"
		fd, err := unix.Openat(dir, temporary, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
		if err == unix.EEXIST {
			continue
		}
		if err != nil {
			return err
		}
		output = os.NewFile(uintptr(fd), temporary)
		break
	}
	if output == nil {
		return os.ErrExist
	}
	completed := false
	defer func() {
		output.Close()
		if !completed {
			_ = unix.Unlinkat(dir, temporary, 0)
		}
	}()
	if _, err := io.Copy(output, contextReader{ctx: ctx, r: input}); err != nil {
		return err
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	if err := unix.Renameat2(dir, temporary, dir, base, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	completed = true
	return unix.Fsync(dir)
}

func runDesktop(args []string) error {
	flags := flag.NewFlagSet("whale-library", flag.ContinueOnError)
	library := flags.String("library", "", "覆盖用户配置中的馆藏根目录")
	metadata := flags.String("metadata", "", "覆盖元数据目录")
	taxonomy := flags.String("taxonomy", "", "覆盖多语言分类 JSON 路径")
	index := flags.String("index", "", "覆盖索引缓存路径")
	showVersion := flags.Bool("version", false, "显示版本")
	if err := flags.Parse(args); err != nil {
		return err
	}
	*library = invocationPath(*library)
	*metadata = invocationPath(*metadata)
	*taxonomy = invocationPath(*taxonomy)
	*index = invocationPath(*index)
	if *showVersion {
		fmt.Printf("whale-library %s\n", version)
		return nil
	}
	cfg, loadErr := appconfig.Load()
	if *library != "" {
		cfg.LibraryDir = *library
		loadErr = nil
	}
	if *metadata != "" {
		cfg.MetadataDir = *metadata
	}
	if *taxonomy != "" {
		cfg.TaxonomyPath = *taxonomy
	}
	hub := &catalogHub{}
	startupError := ""
	if loadErr != nil {
		startupError = loadErr.Error()
	}
	if cfg.LibraryDir != "" {
		if absolute, absErr := filepath.Abs(cfg.LibraryDir); absErr == nil {
			cfg.LibraryDir = filepath.Clean(absolute)
		}
		resolved, err := cfg.CatalogConfig()
		if err == nil {
			if *index != "" {
				resolved.IndexPath = *index
			}
			cat := catalog.New(resolved)
			if err = cat.Refresh(context.Background()); err == nil {
				hub.replace(cat, cfg.LibraryDir)
			} else {
				_ = cat.Close()
			}
		}
		if err != nil {
			startupError = err.Error()
		}
	}
	defer hub.close()
	assets, err := fs.Sub(webFiles, "web")
	if err != nil {
		return err
	}
	app := &DesktopApp{hub: hub, startupError: startupError}
	return wails.Run(&options.App{
		Title: "馆藏书架", Width: 1280, Height: 840, MinWidth: 960, MinHeight: 640,
		AssetServer: &assetserver.Options{Assets: assets, Handler: newHandler(hub, "wails", assets)},
		Bind:        []interface{}{app}, OnStartup: app.startup,
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "whale-local-library-v1", OnSecondInstanceLaunch: func(options.SecondInstanceData) { wailsruntime.WindowUnminimise(app.ctx); wailsruntime.Show(app.ctx) }},
	})
}

func main() {
	if err := runDesktop(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}
