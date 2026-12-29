// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeTaxonomy(t *testing.T, cfg *Config, content string) {
	t.Helper()
	if cfg.TaxonomyPath == "" {
		cfg.TaxonomyPath = filepath.Join(filepath.Dir(cfg.IndexPath), "taxonomy.json")
	}
	if err := os.WriteFile(cfg.TaxonomyPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTaxonomyReturnsSixLanguageLabels(t *testing.T) {
	cfg := fixture(t, 3)
	writeTaxonomy(t, &cfg, `{
		"name": "Example taxonomy",
		"labels": {
			"I2": {"zh-CN":"中国文学","en-US":"Chinese literature","ar-SA":"الأدب الصيني","fr-FR":"Littérature chinoise","ru-RU":"Китайская литература","es-ES":"Literatura china"},
			"I 文学": {"zh-CN":"文学","en-US":"Literature","ar-SA":"الأدب","fr-FR":"Littérature","ru-RU":"Литература","es-ES":"Literatura"}
		}
	}`)
	c := New(cfg)
	defer c.Close()
	result, err := c.Search(context.Background(), "测试图书", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Taxonomy != "Example taxonomy" || len(result.Items) != 1 {
		t.Fatalf("taxonomy result = %+v", result)
	}
	book := result.Items[0]
	bookLabels := map[string]string{
		"zh-CN": "中国文学", "en-US": "Chinese literature", "ar-SA": "الأدب الصيني",
		"fr-FR": "Littérature chinoise", "ru-RU": "Китайская литература", "es-ES": "Literatura china",
	}
	if !reflect.DeepEqual(book.CategoryLabels, bookLabels) || book.Code != "I2" || book.Category != "I 文学" {
		t.Fatalf("book labels or original category changed: %+v", book)
	}
	categories, err := c.Categories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	categoryLabels := map[string]string{
		"zh-CN": "文学", "en-US": "Literature", "ar-SA": "الأدب",
		"fr-FR": "Littérature", "ru-RU": "Литература", "es-ES": "Literatura",
	}
	if categories.Taxonomy != "Example taxonomy" || len(categories.Items) != 1 || categories.Items[0].Name != "I 文学" || categories.Items[0].Count != 1 || !reflect.DeepEqual(categories.Items[0].Labels, categoryLabels) {
		t.Fatalf("category labels = %+v", categories)
	}
}

func TestBuiltinTaxonomyHas22CategoriesInSixLanguages(t *testing.T) {
	document, err := builtinTaxonomy()
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Labels) != 22 {
		t.Fatalf("builtin categories = %d, want 22", len(document.Labels))
	}
	languages := []string{"zh-CN", "en-US", "ar-SA", "fr-FR", "ru-RU", "es-ES"}
	for code, labels := range document.Labels {
		for _, language := range languages {
			if labels[language] == "" {
				t.Errorf("%s lacks %s", code, language)
			}
		}
	}
}

func TestBuiltinTaxonomyProvidesLabelsWithoutConfiguration(t *testing.T) {
	cfg := fixture(t, 3)
	c := New(cfg)
	defer c.Close()
	result, err := c.Search(context.Background(), "测试图书", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || result.Items[0].CategoryLabels["en-US"] != "Literature" || result.Items[0].CategoryLabels["ar-SA"] != "الأدب" {
		t.Fatalf("builtin book labels = %+v", result.Items)
	}
	categories, err := c.Categories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(categories.Items) != 1 || categories.Items[0].Labels["fr-FR"] != "Littérature" {
		t.Fatalf("builtin category labels = %+v", categories)
	}
}

func TestTaxonomyUnicodeQueriesReturnLabels(t *testing.T) {
	tests := []struct {
		title string
		label string
	}{
		{title: "رواية الاختبار", label: "الأدب"},
		{title: "Тестовый роман", label: "Литература"},
		{title: "Roman d’essai", label: "Littérature"},
		{title: "Novela de prueba", label: "Literatura"},
	}
	for _, test := range tests {
		t.Run(test.label, func(t *testing.T) {
			cfg := fixture(t, 3)
			rows, err := os.ReadFile(cfg.BaseTSV)
			if err != nil {
				t.Fatal(err)
			}
			hash := strings.Split(string(rows), "\t")[0]
			rel := filepath.Join("I 文学", "I2 中国文学", "测试图书0 [NAS0000000000000001].pdf")
			entry := strings.Join([]string{hash, "", "", "zh", test.title, "测试作者", "", "", rel}, "\t") + "\n"
			if err := os.WriteFile(filepath.Join(cfg.MetadataDir, "入库.tsv"), []byte(entry), 0o600); err != nil {
				t.Fatal(err)
			}
			writeTaxonomy(t, &cfg, `{"name":"多语言","labels":{"I2":{"ar-SA":"الأدب","ru-RU":"Литература","fr-FR":"Littérature","es-ES":"Literatura"}}}`)
			c := New(cfg)
			defer c.Close()
			result, err := c.Search(context.Background(), test.title, 10, 0)
			if err != nil || result.Total != 1 || len(result.Items) != 1 {
				t.Fatalf("unicode search = %+v, %v", result, err)
			}
			if got := result.Items[0].CategoryLabels[testLanguage(test.label)]; got != test.label {
				t.Fatalf("localized label = %q, want %q", got, test.label)
			}
		})
	}
}

func testLanguage(label string) string {
	switch label {
	case "الأدب":
		return "ar-SA"
	case "Литература":
		return "ru-RU"
	case "Littérature":
		return "fr-FR"
	default:
		return "es-ES"
	}
}

func TestTaxonomyRejectsInvalidDocuments(t *testing.T) {
	tooManyLabels := strings.Builder{}
	tooManyLabels.WriteString(`{"name":"too many","labels":{`)
	for i := 0; i < 50001; i++ {
		if i > 0 {
			tooManyLabels.WriteByte(',')
		}
		fmt.Fprintf(&tooManyLabels, `%q:{"en":"x"}`, fmt.Sprintf("code-%d", i))
	}
	tooManyLabels.WriteString(`}}`)
	tests := []struct {
		name    string
		content []byte
	}{
		{name: "over four MiB", content: []byte(`{"name":"large","labels":{}}` + strings.Repeat(" ", 4<<20))},
		{name: "too many categories", content: []byte(tooManyLabels.String())},
		{name: "category code over 64 runes", content: []byte(`{"name":"bad","labels":{"` + strings.Repeat("类", 65) + `":{"en":"Literature"}}}`)},
		{name: "label over 256 runes", content: []byte(`{"name":"bad","labels":{"I":{"en":"` + strings.Repeat("文", 257) + `"}}}`)},
		{name: "invalid BCP47", content: []byte(`{"name":"bad","labels":{"I":{"zh_CN":"文学"}}}`)},
		{name: "empty language", content: []byte(`{"name":"bad","labels":{"I":{"":"文学"}}}`)},
		{name: "empty label", content: []byte(`{"name":"bad","labels":{"I":{"en":""}}}`)},
		{name: "empty localized labels", content: []byte(`{"name":"bad","labels":{"I":{}}}`)},
		{name: "null localized labels", content: []byte(`{"name":"bad","labels":{"I":null}}`)},
		{name: "null labels object", content: []byte(`{"name":"bad","labels":null}`)},
		{name: "unknown field", content: []byte(`{"name":"bad","labels":{},"unexpected":true}`)},
		{name: "malformed JSON", content: []byte(`{"name":"bad","labels":{`)},
		{name: "invalid UTF-8", content: append([]byte(`{"name":"`), append([]byte{0xff}, []byte(`","labels":{}}`)...)...)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseTaxonomy(test.content); err == nil {
				t.Fatal("invalid taxonomy was accepted")
			}
		})
	}
}

func TestTaxonomyExplicitMissingPathFailsRefresh(t *testing.T) {
	cfg := fixture(t, 3)
	cfg.TaxonomyPath = filepath.Join(filepath.Dir(cfg.IndexPath), "missing-taxonomy.json")
	c := New(cfg)
	defer c.Close()
	err := c.Refresh(context.Background())
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), cfg.TaxonomyPath) {
		t.Fatalf("missing taxonomy error = %v", err)
	}
}

func TestTaxonomyReloadDoesNotRebuildBookIndex(t *testing.T) {
	cfg := fixture(t, 3)
	writeTaxonomy(t, &cfg, `{"name":"旧分类","labels":{"I2":{"zh-CN":"旧文学"},"I 文学":{"zh-CN":"旧文学"}}}`)
	c := New(cfg)
	defer c.Close()
	before, err := c.Search(context.Background(), "测试图书", 10, 0)
	if err != nil || before.Taxonomy != "旧分类" {
		t.Fatalf("initial taxonomy = %+v, %v", before, err)
	}
	indexInfo, err := os.Stat(cfg.IndexPath)
	if err != nil {
		t.Fatal(err)
	}
	taxonomyInfo, err := os.Stat(cfg.TaxonomyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.TaxonomyPath, []byte(`{"name":"新分类","labels":{"I2":{"zh-CN":"新文学"},"I 文学":{"zh-CN":"新文学"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cfg.TaxonomyPath, taxonomyInfo.ModTime(), taxonomyInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	builds := 0
	buildHook = func(stage string) {
		if stage == "beforePublish" {
			builds++
		}
	}
	defer func() { buildHook = nil }()
	after, err := c.Search(context.Background(), "测试图书", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if builds != 0 {
		t.Fatalf("taxonomy change rebuilt book index %d times", builds)
	}
	if after.Taxonomy != "新分类" || len(after.Items) != 1 || after.Items[0].CategoryLabels["zh-CN"] != "新文学" || after.Updated != before.Updated {
		t.Fatalf("reloaded taxonomy = %+v", after)
	}
	afterIndexInfo, err := os.Stat(cfg.IndexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(indexInfo, afterIndexInfo) {
		t.Fatal("taxonomy change replaced the book index")
	}
	if version := storedVersion(cfg.IndexPath); version != "5" {
		t.Fatalf("index version = %s, want 5", version)
	}
	db, err := openReadOnly(cfg.IndexPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var table string
	err = db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='taxonomy'").Scan(&table)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("taxonomy table exists or query failed: table=%q err=%v", table, err)
	}
}

func TestTaxonomyBadReloadKeepsPreviousSnapshot(t *testing.T) {
	cfg := fixture(t, 3)
	writeTaxonomy(t, &cfg, `{"name":"稳定分类","labels":{"I2":{"zh-CN":"文学"}}}`)
	c := New(cfg)
	defer c.Close()
	if _, err := c.Search(context.Background(), "测试图书", 10, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.TaxonomyPath, []byte(`{"name":"损坏","labels":`), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := c.Search(context.Background(), "测试图书", 10, 0)
	if err != nil || !strings.Contains(result.TaxonomyError, cfg.TaxonomyPath) {
		t.Fatalf("damaged taxonomy result = %+v, err=%v", result, err)
	}
	if result.Taxonomy != "稳定分类" || len(result.Items) != 1 {
		t.Fatalf("damaged taxonomy interrupted catalog: %+v", result)
	}
	c.mu.RLock()
	name := c.taxonomyName
	label := c.taxonomy["I2"]["zh-CN"]
	c.mu.RUnlock()
	if name != "稳定分类" || label != "文学" {
		t.Fatalf("bad reload partially replaced taxonomy: name=%q label=%q", name, label)
	}
	if err := os.WriteFile(cfg.TaxonomyPath, []byte(`{"name":"稳定分类","labels":{"I2":{"zh-CN":"文学"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, err := c.Search(context.Background(), "测试图书", 10, 0)
	if err != nil || restored.TaxonomyError != "" {
		t.Fatalf("restored taxonomy warning = %q, err=%v", restored.TaxonomyError, err)
	}
}

func TestTaxonomyInitialInvalidFailsClosed(t *testing.T) {
	cfg := fixture(t, 3)
	writeTaxonomy(t, &cfg, `{"name":"损坏","labels":`)
	c := New(cfg)
	defer c.Close()
	if _, err := c.Search(context.Background(), "测试图书", 10, 0); err == nil {
		t.Fatal("initial invalid taxonomy unexpectedly served an empty label set")
	}
}

func TestCatalogConfigTaxonomyPathJSON(t *testing.T) {
	data, err := json.Marshal(Config{TaxonomyPath: "taxonomy.json"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"taxonomy_path":"taxonomy.json"`) || strings.Contains(string(data), `"TaxonomyPath"`) {
		t.Fatalf("taxonomy path JSON = %s", data)
	}
	data, err = json.Marshal(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "taxonomy_path") {
		t.Fatalf("empty taxonomy path was not omitted: %s", data)
	}
}
