// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package catalog

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

const builtinTaxonomyStamp = "builtin-clc-v1"

//go:embed default_taxonomy.json
var builtinTaxonomyJSON []byte

var builtinTaxonomy = sync.OnceValues(func() (taxonomyDocument, error) {
	return parseTaxonomy(builtinTaxonomyJSON)
})

const (
	maxTaxonomyBytes      = 4 << 20
	maxTaxonomyCategories = 50000
	maxTaxonomyCodeRunes  = 64
	maxTaxonomyLabelRunes = 256
)

var taxonomyLanguageTag = regexp.MustCompile(`(?i)^(?:[a-z]{2,3}(?:-[a-z]{3}){0,3}|[a-z]{4}|[a-z]{5,8})(?:-[a-z]{4})?(?:-(?:[a-z]{2}|[0-9]{3}))?(?:-(?:[a-z0-9]{5,8}|[0-9][a-z0-9]{3}))*(?:-[0-9a-wy-z](?:-[a-z0-9]{2,8})+)*(?:-x(?:-[a-z0-9]{1,8})+)?$|^x(?:-[a-z0-9]{1,8})+$`)

type taxonomyDocument struct {
	Name   string                       `json:"name"`
	Labels map[string]map[string]string `json:"labels"`
}

func parseTaxonomy(data []byte) (taxonomyDocument, error) {
	if len(data) > maxTaxonomyBytes {
		return taxonomyDocument{}, fmt.Errorf("分类文件超过 %d 字节", maxTaxonomyBytes)
	}
	if !utf8.Valid(data) {
		return taxonomyDocument{}, errors.New("分类文件不是有效的 UTF-8")
	}
	var document taxonomyDocument
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return taxonomyDocument{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return taxonomyDocument{}, errors.New("分类文件包含多个 JSON 值")
		}
		return taxonomyDocument{}, err
	}
	if document.Labels == nil {
		return taxonomyDocument{}, errors.New("分类文件缺少 labels 对象")
	}
	if len(document.Labels) > maxTaxonomyCategories {
		return taxonomyDocument{}, fmt.Errorf("分类数超过 %d", maxTaxonomyCategories)
	}
	for code, labels := range document.Labels {
		if utf8.RuneCountInString(code) > maxTaxonomyCodeRunes {
			return taxonomyDocument{}, fmt.Errorf("分类码超过 %d 个 rune", maxTaxonomyCodeRunes)
		}
		if len(labels) == 0 {
			return taxonomyDocument{}, errors.New("分类标签不能为空")
		}
		for language, label := range labels {
			if language == "" || !taxonomyLanguageTag.MatchString(language) {
				return taxonomyDocument{}, fmt.Errorf("无效的语言标签键 %q", language)
			}
			if strings.TrimSpace(label) == "" {
				return taxonomyDocument{}, errors.New("分类标签内容不能为空")
			}
			if utf8.RuneCountInString(label) > maxTaxonomyLabelRunes {
				return taxonomyDocument{}, fmt.Errorf("分类标签超过 %d 个 rune", maxTaxonomyLabelRunes)
			}
		}
	}
	return document, nil
}

func currentTaxonomyStamp(cfg Config) (string, error) {
	if cfg.TaxonomyPath == "" {
		return builtinTaxonomyStamp, nil
	}
	info, err := os.Stat(configPath(cfg.LibraryDir, cfg.TaxonomyPath))
	if os.IsNotExist(err) {
		return "missing", nil
	}
	if err != nil {
		return "", fmt.Errorf("检查分类文件：%w", err)
	}
	return fileIdentity(info), nil
}

func readTaxonomy(cfg Config) (taxonomyDocument, string, error) {
	if cfg.TaxonomyPath == "" {
		document, err := builtinTaxonomy()
		return document, builtinTaxonomyStamp, err
	}
	path := configPath(cfg.LibraryDir, cfg.TaxonomyPath)
	file, err := os.Open(path)
	if err != nil {
		return taxonomyDocument{}, "", fmt.Errorf("读取分类文件 %s：%w", path, err)
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil {
		return taxonomyDocument{}, "", fmt.Errorf("检查分类文件 %s：%w", path, err)
	}
	if before.Size() > maxTaxonomyBytes {
		return taxonomyDocument{}, "", fmt.Errorf("分类文件超过 %d 字节", maxTaxonomyBytes)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTaxonomyBytes+1))
	if err != nil {
		return taxonomyDocument{}, "", fmt.Errorf("读取分类文件 %s：%w", path, err)
	}
	after, err := file.Stat()
	if err != nil {
		return taxonomyDocument{}, "", fmt.Errorf("检查分类文件 %s：%w", path, err)
	}
	if fileIdentity(before) != fileIdentity(after) {
		return taxonomyDocument{}, "", fmt.Errorf("分类文件在读取期间发生变化：%s", path)
	}
	document, err := parseTaxonomy(data)
	if err != nil {
		return taxonomyDocument{}, "", fmt.Errorf("解析分类文件 %s：%w", path, err)
	}
	return document, fileIdentity(after), nil
}

func cloneLabels(labels map[string]string) map[string]string {
	if len(labels) == 0 {
		return nil
	}
	clone := make(map[string]string, len(labels))
	for language, label := range labels {
		clone[language] = label
	}
	return clone
}
