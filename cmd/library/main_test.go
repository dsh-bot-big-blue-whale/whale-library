// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"whale/library/internal/catalog"
)

type stubCatalog struct {
	result        catalog.SearchResult
	path          string
	err           error
	query         string
	category      string
	categories    []catalog.CategoryCount
	taxonomy      string
	limit, offset int
}

func (s *stubCatalog) Search(_ context.Context, q string, limit, offset int) (catalog.SearchResult, error) {
	s.query, s.limit, s.offset = q, limit, offset
	return s.result, s.err
}
func (s *stubCatalog) OpenBook(context.Context, string) (catalog.BookFile, error) {
	if s.err != nil {
		return catalog.BookFile{}, s.err
	}
	file, err := os.Open(s.path)
	if err != nil {
		return catalog.BookFile{}, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return catalog.BookFile{}, err
	}
	return catalog.BookFile{Name: filepath.Base(s.path), File: file, Info: info}, nil
}
func (s *stubCatalog) SearchInCategory(ctx context.Context, q, category string, limit, offset int) (catalog.SearchResult, error) {
	s.category = category
	return s.Search(ctx, q, limit, offset)
}
func (s *stubCatalog) Categories(context.Context) (catalog.CategoryResult, error) {
	return catalog.CategoryResult{Items: s.categories, Taxonomy: s.taxonomy}, s.err
}

func testServer(t *testing.T, cat *stubCatalog) http.Handler {
	t.Helper()
	return newHandler(cat, "127.0.0.1:16882", fstest.MapFS{
		"index.html":  {Data: []byte("<html>图书馆</html>")},
		"app.js":      {Data: []byte("ok")},
		"style.css":   {Data: []byte("ok")},
		"license.txt": {Data: []byte("MITNC")},
		"notice.txt":  {Data: []byte("NOTICE")},
	})
}

func TestLegalTextRoutes(t *testing.T) {
	h := testServer(t, &stubCatalog{})
	for path, text := range map[string]string{"/license.txt": "MITNC", "/notice.txt": "NOTICE"} {
		w := request(t, h, http.MethodGet, path)
		if w.Code != 200 || !strings.Contains(w.Body.String(), text) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
}

func TestCategoriesAndCategorySearch(t *testing.T) {
	cat := &stubCatalog{categories: []catalog.CategoryCount{{Name: "I 文学", Count: 12}}, taxonomy: "示范分类"}
	h := testServer(t, cat)
	w := request(t, h, http.MethodGet, "/api/categories")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "I 文学") || !strings.Contains(w.Body.String(), "示范分类") {
		t.Fatalf("categories: %d %s", w.Code, w.Body)
	}
	w = request(t, h, http.MethodGet, "/api/search?category=I+%E6%96%87%E5%AD%A6")
	if w.Code != 200 || cat.category != "I 文学" {
		t.Fatalf("category search: %d %+v", w.Code, cat)
	}
}

func TestCategoryQueryIsNotTruncatedAtEightyRunes(t *testing.T) {
	category := strings.Repeat("类", 90)
	cat := &stubCatalog{}
	h := testServer(t, cat)
	w := request(t, h, http.MethodGet, "/api/search?category="+url.QueryEscape(category))
	if w.Code != 200 || cat.category != category {
		t.Fatalf("long category was truncated: got %d runes, status %d", len([]rune(cat.category)), w.Code)
	}
}

func request(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, nil)
	r.Host = "127.0.0.1:16882"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestSearchHostAndPagination(t *testing.T) {
	cat := &stubCatalog{result: catalog.SearchResult{Items: []catalog.Book{{Title: "电化学"}}, Total: 41, Indexed: 100}}
	h := testServer(t, cat)
	w := request(t, h, http.MethodGet, "/api/search?q=%E7%94%B5%E5%8C%96%E5%AD%A6&limit=20&offset=40")
	if w.Code != 200 || cat.query != "电化学" || cat.limit != 20 || cat.offset != 40 {
		t.Fatalf("bad search: %d %+v", w.Code, cat)
	}
	var got catalog.SearchResult
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Total != 41 {
		t.Fatalf("bad json: %s %v", w.Body, err)
	}
	if got := request(t, h, http.MethodGet, "/api/search?offset=nope"); got.Code != 400 {
		t.Fatalf("invalid offset = %d", got.Code)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/search", nil)
	r.Host = "evil.example"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("foreign host = %d", w.Code)
	}
}

func TestDownloadAndErrors(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "book.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("pdf-content"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	cat := &stubCatalog{path: f.Name()}
	h := testServer(t, cat)
	w := request(t, h, http.MethodGet, "/api/file?id=0123456789abcdef01234567")
	body, _ := io.ReadAll(w.Result().Body)
	if w.Code != 200 || string(body) != "pdf-content" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("bad download: %d %q %s", w.Code, body, w.Header())
	}
	cat.err = catalog.ErrNotFound
	if got := request(t, h, http.MethodGet, "/api/file?id=0123456789abcdef01234567"); got.Code != 404 {
		t.Fatalf("unknown book = %d", got.Code)
	}
	cat.err = errors.New("index unavailable")
	if got := request(t, h, http.MethodGet, "/api/search"); got.Code != 503 {
		t.Fatalf("index failure = %d", got.Code)
	}
}

func TestLibraryHasNoSeedRoutes(t *testing.T) {
	h := testServer(t, &stubCatalog{})
	for _, path := range []string{"/search", "/status", "/matches", "/action", "/library/search", "/library/file"} {
		if got := request(t, h, http.MethodGet, path); got.Code != 404 {
			t.Fatalf("seed route %s = %d", path, got.Code)
		}
	}
	if got := request(t, h, http.MethodPost, "/api/search"); got.Code != 405 {
		t.Fatalf("post search = %d", got.Code)
	}
	if got := request(t, h, http.MethodGet, "/"); got.Code != 200 || !strings.Contains(got.Body.String(), "图书馆") {
		t.Fatalf("index = %d %s", got.Code, got.Body)
	}
}

func TestInvocationPathUsesOriginalWorkingDirectory(t *testing.T) {
	original := t.TempDir()
	t.Setenv("OWD", original)
	if got := invocationPath("relative/book"); got != filepath.Join(original, "relative/book") {
		t.Fatalf("unexpected invocation path %q", got)
	}
	absolute := filepath.Join(original, "book")
	if got := invocationPath(absolute); got != absolute {
		t.Fatalf("absolute path changed: %q", got)
	}
	if got := invocationPath(""); got != "" {
		t.Fatalf("empty path changed: %q", got)
	}
}
