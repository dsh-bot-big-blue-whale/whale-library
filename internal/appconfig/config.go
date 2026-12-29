// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package appconfig

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"whale/library/internal/catalog"
)

var ErrLibraryRequired = errors.New("请先选择馆藏根目录")

type Config struct {
	LibraryDir   string `json:"library_dir"`
	MetadataDir  string `json:"metadata_dir"`
	Manifest     string `json:"manifest"`
	BaseTSV      string `json:"base_tsv"`
	DeltaTSV     string `json:"delta_tsv"`
	TaxonomyPath string `json:"taxonomy_path,omitempty"`
}

func Defaults() Config {
	return Config{MetadataDir: "管理", Manifest: "管理/藏书文件清单.list", BaseTSV: "中图三级.tsv", DeltaTSV: "中图三级增量.tsv"}
}

func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "whale-library", "settings.json"), nil
}

func Load() (Config, error) {
	path, err := settingsPath()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Defaults(), nil
	}
	if err != nil {
		return Config{}, err
	}
	cfg := Defaults()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("读取用户配置：%w", err)
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.LibraryDir == "" {
		return ErrLibraryRequired
	}
	info, err := os.Stat(c.LibraryDir)
	if err != nil {
		return fmt.Errorf("馆藏根目录不可用：%w", err)
	}
	if !info.IsDir() {
		return errors.New("馆藏根目录不是目录")
	}
	if c.MetadataDir == "" || c.Manifest == "" || c.BaseTSV == "" || c.DeltaTSV == "" {
		return errors.New("馆藏输入路径不能为空")
	}
	return nil
}

func (c *Config) normalize() error {
	if err := c.Validate(); err != nil {
		return err
	}
	absolute, err := filepath.Abs(c.LibraryDir)
	if err != nil {
		return err
	}
	c.LibraryDir = filepath.Clean(absolute)
	return nil
}

func Save(c Config) error {
	if err := (&c).normalize(); err != nil {
		return err
	}
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	file, err := os.CreateTemp(filepath.Dir(path), ".settings-*.json")
	if err != nil {
		return err
	}
	tmp := file.Name()
	ok := false
	defer func() {
		file.Close()
		if !ok {
			os.Remove(tmp)
		}
	}()
	if err := file.Chmod(0o600); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func resolve(root, path string) string {
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, path)
}

func (c Config) CatalogConfig() (catalog.Config, error) {
	if err := (&c).normalize(); err != nil {
		return catalog.Config{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return catalog.Config{}, err
	}
	identity := c.LibraryDir + "\n" + c.MetadataDir + "\n" + c.Manifest + "\n" + c.BaseTSV + "\n" + c.DeltaTSV + "\n" + c.TaxonomyPath
	digest := sha256.Sum256([]byte(identity))
	name := "index-" + hex.EncodeToString(digest[:])[:16] + ".sqlite"
	return catalog.Config{
		LibraryDir:   resolve(c.LibraryDir, "藏书"),
		MetadataDir:  resolve(c.LibraryDir, c.MetadataDir),
		Manifest:     resolve(c.LibraryDir, c.Manifest),
		BaseTSV:      c.BaseTSV,
		DeltaTSV:     c.DeltaTSV,
		TaxonomyPath: resolve(c.LibraryDir, c.TaxonomyPath),
		IndexPath:    filepath.Join(cache, "whale-library", name),
	}, nil
}
