// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"whale/library/internal/catalog"
)

func invocationPath(value string) string {
	if value == "" || filepath.IsAbs(value) {
		return value
	}
	if original := os.Getenv("OWD"); original != "" {
		return filepath.Join(original, value)
	}
	return value
}

//go:embed web/*
var webFiles embed.FS

type catalogService interface {
	Search(context.Context, string, int, int) (catalog.SearchResult, error)
	SearchInCategory(context.Context, string, string, int, int) (catalog.SearchResult, error)
	Categories(context.Context) (catalog.CategoryResult, error)
	OpenBook(context.Context, string) (catalog.BookFile, error)
}

type handler struct {
	catalog   catalogService
	host      string
	assets    fs.FS
	bookID    *regexp.Regexp
	downloads chan struct{}
}

func newHandler(cat catalogService, host string, assets fs.FS) http.Handler {
	return &handler{catalog: cat, host: host, assets: assets, bookID: regexp.MustCompile(`^[0-9a-f]{24}$`), downloads: make(chan struct{}, 2)}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if r.Host != h.host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.json(w, http.StatusForbidden, map[string]string{"error": "拒绝非本机页面请求"})
		return
	}
	switch r.URL.Path {
	case "/api/search":
		h.search(w, r)
	case "/api/file":
		h.file(w, r)
	case "/api/categories":
		if r.Method != http.MethodGet {
			h.json(w, 405, map[string]string{"error": "只支持读取"})
			return
		}
		result, err := h.catalog.Categories(r.Context())
		if err != nil {
			h.json(w, 503, map[string]string{"error": "分类目录暂不可用"})
			return
		}
		h.json(w, 200, result)
	case "/api/health":
		if r.Method != http.MethodGet {
			h.json(w, 405, map[string]string{"error": "只支持读取"})
			return
		}
		h.json(w, 200, map[string]bool{"ok": true})
	case "/", "/app.js", "/style.css", "/license.txt", "/notice.txt":
		h.static(w, r)
	default:
		h.json(w, 404, map[string]string{"error": "页面不存在"})
	}
}

func (h *handler) json(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (h *handler) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.json(w, 405, map[string]string{"error": "只支持读取"})
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	body, err := fs.ReadFile(h.assets, name)
	if err != nil {
		h.json(w, 404, map[string]string{"error": "页面不存在"})
		return
	}
	contentType := "text/html; charset=utf-8"
	if strings.HasSuffix(name, ".js") {
		contentType = "text/javascript; charset=utf-8"
	}
	if strings.HasSuffix(name, ".css") {
		contentType = "text/css; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(200)
	if r.Method == http.MethodGet {
		_, _ = w.Write(body)
	}
}

func (h *handler) search(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.json(w, 405, map[string]string{"error": "只支持读取"})
		return
	}
	query := []rune(r.URL.Query().Get("q"))
	if len(query) > 80 {
		query = query[:80]
	}
	limit, offset := 40, 0
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			h.json(w, 400, map[string]string{"error": "每页数量应为 1–100"})
			return
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 10000000 {
			h.json(w, 400, map[string]string{"error": "页码位置无效"})
			return
		}
	}
	category := []rune(r.URL.Query().Get("category"))
	if len(category) > 256 {
		category = category[:256]
	}
	result, err := h.catalog.SearchInCategory(r.Context(), string(query), string(category), limit, offset)
	if err != nil {
		log.Printf("catalog search failed: %v", err)
		h.json(w, 503, map[string]string{"error": "馆藏索引暂不可用，请稍后重试"})
		return
	}
	h.json(w, 200, result)
}

func (h *handler) file(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.json(w, 405, map[string]string{"error": "只支持读取"})
		return
	}
	id := r.URL.Query().Get("id")
	if !h.bookID.MatchString(id) {
		h.json(w, 404, map[string]string{"error": "未找到这本馆藏"})
		return
	}
	select {
	case h.downloads <- struct{}{}:
		defer func() { <-h.downloads }()
	default:
		h.json(w, http.StatusServiceUnavailable, map[string]string{"error": "已有两个下载正在进行，请稍后重试"})
		return
	}
	book, err := h.catalog.OpenBook(r.Context(), id)
	if errors.Is(err, catalog.ErrNotFound) {
		h.json(w, 404, map[string]string{"error": "未找到这本馆藏"})
		return
	}
	if err != nil {
		h.json(w, 503, map[string]string{"error": "馆藏文件暂不可用"})
		return
	}
	defer book.File.Close()
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(book.Name)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": book.Name}))
	http.ServeContent(w, r, book.Name, book.Info.ModTime(), book.File)
}
