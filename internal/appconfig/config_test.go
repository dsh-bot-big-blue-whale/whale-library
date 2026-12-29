// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package appconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUserConfigRoundTripAndPerLibraryCache(t *testing.T) {
	home := t.TempDir()
	configHome := filepath.Join(home, "config")
	cacheHome := filepath.Join(home, "cache")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	cfg, err := Load()
	if err != nil || cfg.LibraryDir != "" {
		t.Fatalf("first run: %+v, %v", cfg, err)
	}
	library := filepath.Join(home, "书库")
	if err := os.Mkdir(library, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg.LibraryDir = library
	cfg.TaxonomyPath = "管理/taxonomy.json"
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil || loaded.LibraryDir != library || loaded.TaxonomyPath != "管理/taxonomy.json" {
		t.Fatalf("round trip: %+v, %v", loaded, err)
	}
	first, err := loaded.CatalogConfig()
	if err != nil {
		t.Fatal(err)
	}
	if first.LibraryDir != filepath.Join(library, "藏书") {
		t.Fatalf("book directory = %s", first.LibraryDir)
	}
	if !strings.HasPrefix(first.IndexPath, cacheHome+string(os.PathSeparator)) {
		t.Fatalf("index outside user cache: %s", first.IndexPath)
	}
	if first.TaxonomyPath != filepath.Join(library, "管理", "taxonomy.json") {
		t.Fatalf("taxonomy path = %s", first.TaxonomyPath)
	}
	loaded.TaxonomyPath = "管理/other-taxonomy.json"
	changedTaxonomy, err := loaded.CatalogConfig()
	if err != nil {
		t.Fatal(err)
	}
	if first.IndexPath == changedTaxonomy.IndexPath {
		t.Fatal("different taxonomy paths share one index")
	}
	loaded.TaxonomyPath = "管理/taxonomy.json"
	other := filepath.Join(home, "另一书库")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	loaded.LibraryDir = other
	second, err := loaded.CatalogConfig()
	if err != nil {
		t.Fatal(err)
	}
	if first.IndexPath == second.IndexPath {
		t.Fatal("different libraries share one index")
	}
	info, err := os.Stat(filepath.Join(configHome, "whale-library", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode = %o", info.Mode().Perm())
	}
}

func TestMalformedConfigFailsClearly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "whale-library", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("malformed settings silently ignored")
	}
}

func TestLibraryRequired(t *testing.T) {
	if err := (Config{}).Validate(); err != ErrLibraryRequired {
		t.Fatalf("error = %v", err)
	}
}

func TestEmptyTaxonomyPathStaysDisabled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	library := filepath.Join(home, "书库")
	if err := os.Mkdir(library, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	cfg.LibraryDir = library
	catalogCfg, err := cfg.CatalogConfig()
	if err != nil {
		t.Fatal(err)
	}
	if catalogCfg.TaxonomyPath != "" {
		t.Fatalf("empty taxonomy path became %q", catalogCfg.TaxonomyPath)
	}
}
