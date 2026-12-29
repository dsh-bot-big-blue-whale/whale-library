// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"whale/library/internal/catalog"
)

type scheduledCatalog struct{ *catalog.Catalog }

func (c scheduledCatalog) OpenBook(ctx context.Context, id string) (catalog.BookFile, error) {
	book, err := c.Catalog.OpenBook(ctx, id)
	// 让出调度权，模拟高负载下文件打开后得到调度的正常执行序列。
	for i := 0; i < 100; i++ {
		runtime.Gosched()
	}
	return book, err
}

func securityCatalog(t *testing.T) (*catalog.Catalog, string, string) {
	t.Helper()
	root := t.TempDir()
	library := filepath.Join(root, "library")
	metadata := filepath.Join(root, "metadata")
	if err := os.MkdirAll(library, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(metadata, 0o755); err != nil {
		t.Fatal(err)
	}
	allowedDir := filepath.Join(library, "allowed")
	secretDir := filepath.Join(root, "secret")
	if err := os.MkdirAll(allowedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(secretDir, 0o755); err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(allowedDir, "book.pdf")
	if err := os.WriteFile(allowed, []byte("PUBLIC-BOOK"), 0o600); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(secretDir, "book.pdf")
	if err := os.WriteFile(secret, []byte("PRIVATE-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(metadata, "藏书文件清单.list"), []byte("藏书/current/book.pdf\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"中图三级.tsv", "中图三级增量.tsv"} {
		if err := os.WriteFile(filepath.Join(metadata, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(library, "current")
	if err := os.Symlink(allowedDir, link); err != nil {
		t.Fatal(err)
	}
	cfg := catalog.Config{LibraryDir: library, MetadataDir: metadata,
		Manifest: filepath.Join(metadata, "藏书文件清单.list"), BaseTSV: filepath.Join(metadata, "中图三级.tsv"),
		DeltaTSV: filepath.Join(metadata, "中图三级增量.tsv"), IndexPath: filepath.Join(root, "index.sqlite")}
	cat := catalog.New(cfg)
	if err := cat.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cat.Close() })
	return cat, allowed, secret
}

// 这是真实文件系统竞争，不是静态扫描：在 Locate 的校验与 os.Open 之间翻转父目录链接。
func TestDownloadSymlinkRaceNeverLeaksOutsideLibrary(t *testing.T) {
	cat, allowed, secret := securityCatalog(t)
	h := newHandler(scheduledCatalog{cat}, "127.0.0.1:16882", fstest.MapFS{"index.html": {Data: []byte("ok")}})
	// 与 catalog.TestCatalogSearchPaginationAndLocate 的 id 算法一致。
	// 通过实际搜索取得 id，避免测试依赖私有字段。
	result, err := cat.Search(context.Background(), "book", 10, 0)
	if err != nil || len(result.Items) != 1 {
		t.Fatalf("search fixture: %+v, %v", result, err)
	}
	url := "/api/file?id=" + result.Items[0].ID
	var leaked atomic.Bool
	var renamed, swapErrors atomic.Int64
	var lastSwapError atomic.Value
	stop := make(chan struct{})
	go func() {
		for i := 0; !leaked.Load(); i++ {
			select {
			case <-stop:
				return
			default:
			}
			target := filepath.Dir(allowed)
			if i%2 == 0 {
				target = filepath.Dir(secret)
			}
			link := filepath.Join(filepath.Dir(filepath.Dir(allowed)), "current")
			tmp := fmt.Sprintf("%s/.swap-%d", filepath.Dir(link), i)
			if err := os.Symlink(target, tmp); err == nil {
				if err := os.Rename(tmp, link); err != nil {
					swapErrors.Add(1)
					if lastSwapError.Load() == nil {
						lastSwapError.Store(err.Error())
					}
				} else {
					renamed.Add(1)
				}
			} else {
				swapErrors.Add(1)
				if lastSwapError.Load() == nil {
					lastSwapError.Store(err.Error())
				}
			}
		}
	}()
	defer close(stop)
	counts := map[string]int{}
	deadline := time.Now().Add(15 * time.Second)
	for i := 0; i < 20000 && time.Now().Before(deadline) && !leaked.Load(); i++ {
		r := httptest.NewRequest(http.MethodGet, url, nil)
		r.Host = "127.0.0.1:16882"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body, _ := io.ReadAll(w.Result().Body)
		counts[fmt.Sprintf("%d:%s", w.Code, body)]++
		if string(body) == "PRIVATE-SECRET" {
			leaked.Store(true)
			t.Fatalf("第 %d 次请求越权读到了馆藏目录外的秘密文件", i)
		}
	}
	t.Logf("responses: %+v, renamed=%d, swapErrors=%d, lastError=%v", counts, renamed.Load(), swapErrors.Load(), lastSwapError.Load())
}
