// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package catalog

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, sizes ...int64) Config {
	t.Helper()
	root := t.TempDir()
	library := filepath.Join(root, "藏书")
	management := filepath.Join(root, "管理")
	if err := os.MkdirAll(library, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(management, 0o755); err != nil {
		t.Fatal(err)
	}
	var list, metadata strings.Builder
	for i, size := range sizes {
		name := fmt.Sprintf("测试图书%d [NAS%016x].pdf", i, i+1)
		rel := filepath.Join("I 文学", "I2 中国文学", name)
		full := filepath.Join(library, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		hash := fmt.Sprintf("%064x", sha256.Sum256([]byte(name)))
		fmt.Fprintf(&list, "藏书/%s\n", rel)
		fmt.Fprintf(&metadata, "%s\t%016x\t%s\tI2\n", hash, i+1, rel)
	}
	manifest := filepath.Join(management, "藏书文件清单.list")
	base := filepath.Join(management, "中图三级.tsv")
	delta := filepath.Join(management, "中图三级增量.tsv")
	if err := os.WriteFile(manifest, []byte(list.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base, []byte(metadata.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(delta, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var entries strings.Builder
	for i := range sizes {
		name := fmt.Sprintf("测试图书%d [NAS%016x].pdf", i, i+1)
		rel := filepath.Join("I 文学", "I2 中国文学", name)
		title := fmt.Sprintf("测试图书%d", i)
		if i == 1 {
			title = ""
		}
		hash := fmt.Sprintf("%064x", sha256.Sum256([]byte(name)))
		fmt.Fprintf(&entries, "%s\t\t\tzh\t%s\t测试作者\t\t\t%s\n", hash, title, rel)
	}
	if err := os.WriteFile(filepath.Join(management, "入库.tsv"), []byte(entries.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return Config{LibraryDir: library, MetadataDir: management, Manifest: manifest, BaseTSV: base, DeltaTSV: delta, IndexPath: filepath.Join(root, "index.sqlite")}
}

func TestCatalogSearchPaginationAndOpenBook(t *testing.T) {
	c := New(fixture(t, 3, 5, 8))
	ctx := context.Background()
	if err := c.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(ctx, "测试 图书", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 3 || got.Indexed != 3 || len(got.Items) != 1 || got.Items[0].Title != "测试图书1" {
		t.Fatalf("unexpected search result: %+v", got)
	}
	book, err := c.OpenBook(ctx, got.Items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer book.File.Close()
	if !strings.HasSuffix(book.Name, "测试图书1 [NAS0000000000000002].pdf") {
		t.Fatalf("wrong path: %s", book.Name)
	}
	if _, err := c.OpenBook(ctx, "../../../../etc/passwd"); err == nil {
		t.Fatal("accepted arbitrary path")
	}
	if _, err := c.OpenBook(ctx, strings.Repeat("0", 24)); err == nil {
		t.Fatal("accepted unknown id")
	}
}

func TestManifestWithoutBaseBuildsFallback(t *testing.T) {
	cfg := fixture(t, 3)
	if err := os.WriteFile(cfg.Manifest, []byte("藏书/missing.pdf\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(context.Background(), "missing", 10, 0)
	if err != nil || got.Indexed != 1 || len(got.Items) != 1 || got.Items[0].Code != "?" {
		t.Fatalf("manifest fallback mismatch: %+v, %v", got, err)
	}
}

func TestSixColumnDeltaAndOffShelfRecord(t *testing.T) {
	cfg := fixture(t, 3)
	if err := os.WriteFile(cfg.BaseTSV, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	rel := "T 工业技术/测试书 [NAS0000000000000009].pdf"
	rows := []string{
		"source/9\t" + rel + "\tabcdef\tT0\textra\textra",
		"source/off\tI 文学/已下架.pdf\tabcdef\tI2\textra\textra",
	}
	if err := os.WriteFile(cfg.DeltaTSV, []byte(strings.Join(rows, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.Manifest, []byte("藏书/"+rel+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(context.Background(), "测试书", 10, 0)
	if err != nil || got.Indexed != 1 || len(got.Items) != 1 || got.Items[0].Code != "T0" {
		t.Fatalf("six-column delta mismatch: %+v, %v", got, err)
	}
}

func TestNeedWithoutBaseUsesMetadata(t *testing.T) {
	cfg := fixture(t, 3, 5)
	rows, err := os.ReadFile(cfg.BaseTSV)
	if err != nil {
		t.Fatal(err)
	}
	first := strings.Split(string(rows), "\n")[0] + "\n"
	if err := os.WriteFile(cfg.BaseTSV, []byte(first), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(context.Background(), "测试图书1", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Indexed != 2 || got.Total != 1 || len(got.Items) != 1 || got.Items[0].Title != "测试图书1" {
		t.Fatalf("need record was not backfilled from metadata: %+v", got)
	}
}

func TestNeedWithoutBaseOrMetadataUsesTopLevelCode(t *testing.T) {
	cfg := fixture(t, 3)
	if err := os.WriteFile(cfg.BaseTSV, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(cfg.MetadataDir, "入库.tsv")); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(cfg.LibraryDir, "I 文学", "I2 中国文学")
	newPath := filepath.Join(cfg.LibraryDir, "T 工业技术", "T0 工业技术理论")
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	name := "测试图书0 [NAS0000000000000001].pdf"
	rel := filepath.Join("T 工业技术", "T0 工业技术理论", name)
	if err := os.WriteFile(cfg.Manifest, []byte("藏书/"+rel+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(context.Background(), "测试图书0", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Indexed != 1 || len(got.Items) != 1 || got.Items[0].Code != "T" || got.Items[0].Title != "测试图书0" {
		t.Fatalf("top-level fallback mismatch: %+v", got)
	}
}

func TestEightColumnProductionSchema(t *testing.T) {
	cfg := fixture(t, 7)
	old, err := os.ReadFile(cfg.BaseTSV)
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Split(string(old), "\t")[0]
	rel := filepath.Join("I 文学", "I2 中国文学", "测试图书0 [NAS0000000000000001].pdf")
	line := strings.Join([]string{"zh/source/[NAS0000000000000001].pdf", "旧路径/" + filepath.Base(rel), rel, hash, "7", "123", "I2", "中国文学"}, "\t") + "\n"
	if err := os.WriteFile(cfg.BaseTSV, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	// 入库元数据的来源路径应与八列首列一致，证明不是靠分类路径猜测。
	metadata := strings.Join([]string{"2026-01-01", "1", "1", "zh", "真实书名", "真实作者", "7", hash, "zh/source/[NAS0000000000000001].pdf"}, "\t") + "\n"
	if err := os.WriteFile(filepath.Join(cfg.MetadataDir, "入库.tsv"), []byte(metadata), 0o644); err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(context.Background(), "真实作者", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Indexed != 1 || len(got.Items) != 1 || got.Items[0].Title != "真实书名" || got.Items[0].Size != 7 || got.Items[0].Code != "I2" {
		t.Fatalf("eight-column schema mismatch: %+v", got)
	}
}

func TestReadOnlyConnectionLimit(t *testing.T) {
	c := New(fixture(t, 1))
	defer c.Close()
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := c.db.Stats().MaxOpenConnections; got != 4 {
		t.Fatalf("MaxOpenConnections = %d, want 4", got)
	}
}

func TestManifestSameModTimeStillRefreshes(t *testing.T) {
	cfg := fixture(t, 3, 5)
	oldInfo, err := os.Stat(cfg.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	defer c.Close()
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join("I 文学", "I2 中国文学", "测试图书1 [NAS0000000000000002].pdf")
	if err := os.WriteFile(cfg.Manifest, []byte("藏书/"+rel+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cfg.Manifest, oldInfo.ModTime(), oldInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(context.Background(), "测试图书1", 10, 0)
	if err != nil || got.Total != 1 || len(got.Items) != 1 || got.Items[0].Title != "测试图书1" {
		t.Fatalf("same-mtime manifest update was missed: %+v, %v", got, err)
	}
	removed, err := c.Search(context.Background(), "测试图书0", 10, 0)
	if err != nil || removed.Total != 0 {
		t.Fatalf("same-mtime removal was missed: %+v, %v", removed, err)
	}
}

func TestMetadataChangeRefreshesWithoutManifestChange(t *testing.T) {
	cfg := fixture(t, 3)
	c := New(cfg)
	defer c.Close()
	got, err := c.Search(context.Background(), "测试图书0", 10, 0)
	if err != nil || got.Total != 1 {
		t.Fatalf("initial metadata missing: %+v, %v", got, err)
	}
	rel := filepath.Join("I 文学", "I2 中国文学", "测试图书0 [NAS0000000000000001].pdf")
	hash := fmt.Sprintf("%064x", sha256.Sum256([]byte("测试图书0 [NAS0000000000000001].pdf")))
	entry := strings.Join([]string{hash, "", "", "zh", "新书名", "新作者", "", "", rel}, "\t") + "\n"
	if err := os.WriteFile(filepath.Join(cfg.MetadataDir, "入库.tsv"), []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = c.Search(context.Background(), "新书名", 10, 0)
	if err != nil || got.Total != 1 {
		t.Fatalf("metadata-only update missed: %+v, %v", got, err)
	}
	old, err := c.Search(context.Background(), "测试作者", 10, 0)
	if err != nil || old.Total != 0 {
		t.Fatalf("old metadata remains: %+v, %v", old, err)
	}
}

func TestBuildRejectsChangedInputBeforePublish(t *testing.T) {
	cfg := fixture(t, 3)
	if _, err := Build(cfg); err != nil {
		t.Fatal(err)
	}
	indexInfo, err := os.Stat(cfg.IndexPath)
	if err != nil {
		t.Fatal(err)
	}
	buildHook = func(stage string) {
		if stage == "beforePublish" {
			rel := filepath.Join("I 文学", "I2 中国文学", "测试图书0 [NAS0000000000000001].pdf")
			entry := strings.Join([]string{"changed", "", "", "zh", "混入书名", "新作者", "", "", rel}, "\t") + "\n"
			_ = os.WriteFile(filepath.Join(cfg.MetadataDir, "入库.tsv"), []byte(entry), 0o644)
		}
	}
	defer func() { buildHook = nil }()
	if _, err := Build(cfg); !errors.Is(err, errInputsChanged) {
		t.Fatalf("mixed-generation build published: %v", err)
	}
	after, err := os.Stat(cfg.IndexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(indexInfo, after) {
		t.Fatal("existing index was replaced by mixed-generation build")
	}
}

func TestPublishedStampComesFromBuiltIndex(t *testing.T) {
	cfg := fixture(t, 3)
	c := New(cfg)
	defer c.Close()
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	setTitle := func(title string) {
		t.Helper()
		rows, err := os.ReadFile(cfg.BaseTSV)
		if err != nil {
			t.Fatal(err)
		}
		hash := strings.Split(string(rows), "\t")[0]
		rel := filepath.Join("I 文学", "I2 中国文学", "测试图书0 [NAS0000000000000001].pdf")
		entry := strings.Join([]string{"2026-01-01", "1", "1", "zh", title, "测试作者", "", hash, rel}, "\t") + "\n"
		if err := os.WriteFile(filepath.Join(cfg.MetadataDir, "入库.tsv"), []byte(entry), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setTitle("第二代索引")
	published := 0
	buildHook = func(stage string) {
		if stage == "afterPublish" {
			published++
			if published == 1 {
				setTitle("第三代输入")
			}
		}
	}
	defer func() { buildHook = nil }()
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := c.Search(context.Background(), "第三代输入", 10, 0)
	if err != nil || got.Total != 1 {
		t.Fatalf("post-publish input change was hidden by memory stamp: %+v, %v", got, err)
	}
}

func TestMetadataSearchCacheIsBounded(t *testing.T) {
	cfg := fixture(t, 3)
	old, err := os.ReadFile(cfg.BaseTSV)
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Split(string(old), "\t")[0]
	metadata := strings.Join([]string{"2026-01-01", "1", "1", "zh", strings.Repeat("长书名", 5000), strings.Repeat("A", 20000), "7", hash, "zh/source/[NAS0000000000000001].pdf"}, "\t") + "\n"
	if err := os.WriteFile(filepath.Join(cfg.MetadataDir, "入库.tsv"), []byte(metadata), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	defer c.Close()
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	var title, author, displayTitle, displayAuthor int
	err = c.db.QueryRow("SELECT length(search_title),length(search_author),length(title),length(author) FROM books").Scan(&title, &author, &displayTitle, &displayAuthor)
	if err != nil {
		t.Fatal(err)
	}
	if title > 512 || author > 512 || displayTitle > 2048 || displayAuthor > 2048 {
		t.Fatalf("unbounded metadata cache: search=%d/%d display=%d/%d", title, author, displayTitle, displayAuthor)
	}
}

func TestSearchFindsBeyondBoundedPrefix(t *testing.T) {
	cfg := fixture(t, 3)
	rows, err := os.ReadFile(cfg.BaseTSV)
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Split(string(rows), "\t")[0]
	rel := filepath.Join("I 文学", "I2 中国文学", "测试图书0 [NAS0000000000000001].pdf")
	title := strings.Repeat("长", 70) + "尾部定位"
	metadata := strings.Join([]string{"2026-01-01", "1", "1", "zh", title, "测试作者", "", hash, rel}, "\t") + "\n"
	if err := os.WriteFile(filepath.Join(cfg.MetadataDir, "入库.tsv"), []byte(metadata), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(cfg)
	defer c.Close()
	got, err := c.Search(context.Background(), "尾部定位", 10, 0)
	if err != nil || got.Total != 1 {
		t.Fatalf("full display title was not searchable: %+v, %v", got, err)
	}
}

func TestOpenBookAllowsConfiguredRootSymlink(t *testing.T) {
	cfg := fixture(t, 7)
	root := filepath.Dir(cfg.LibraryDir)
	link := filepath.Join(root, "chosen-library-link")
	if err := os.Symlink(cfg.LibraryDir, link); err != nil {
		t.Fatal(err)
	}
	cfg.LibraryDir = link
	c := New(cfg)
	defer c.Close()
	result, err := c.Search(context.Background(), "测试图书0", 10, 0)
	if err != nil || len(result.Items) != 1 {
		t.Fatalf("search through configured root symlink: %+v, %v", result, err)
	}
	book, err := c.OpenBook(context.Background(), result.Items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer book.File.Close()
	if book.Info.Size() != 7 {
		t.Fatalf("size = %d, want 7", book.Info.Size())
	}
}
