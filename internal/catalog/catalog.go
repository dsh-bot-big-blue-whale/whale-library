// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package catalog

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("book not found")
var errInputsChanged = errors.New("馆藏输入在索引构建期间发生变化")
var bookID = regexp.MustCompile(`^[0-9a-f]{24}$`)

var buildHook func(string)

type Config struct {
	LibraryDir, MetadataDir, Manifest, BaseTSV, DeltaTSV, IndexPath string
	TaxonomyPath                                                    string `json:"taxonomy_path,omitempty"`
}

type Book struct {
	ID             string            `json:"id"`
	Title          string            `json:"title"`
	Author         string            `json:"author"`
	Language       string            `json:"language"`
	Path           string            `json:"path"`
	Category       string            `json:"category"`
	Code           string            `json:"code"`
	Format         string            `json:"format"`
	Size           int64             `json:"size"`
	CategoryLabels map[string]string `json:"category_labels,omitempty"`
}

// BookFile 是已经在受控馆藏目录内安全打开的文件。
// 调用方必须关闭 File；后续读取不再经过可被替换的路径。
type BookFile struct {
	Name string
	File *os.File
	Info os.FileInfo
}

type SearchResult struct {
	Items            []Book `json:"items"`
	Total            int    `json:"total"`
	Indexed          int    `json:"indexed"`
	Updated          string `json:"updated"`
	Taxonomy         string `json:"taxonomy,omitempty"`
	TaxonomyRevision string `json:"taxonomy_revision,omitempty"`
	TaxonomyError    string `json:"taxonomy_error,omitempty"`
}

type CategoryCount struct {
	Name   string            `json:"name"`
	Count  int               `json:"count"`
	Labels map[string]string `json:"labels,omitempty"`
}

type CategoryResult struct {
	Items            []CategoryCount `json:"items"`
	Taxonomy         string          `json:"taxonomy,omitempty"`
	TaxonomyRevision string          `json:"taxonomy_revision,omitempty"`
	TaxonomyError    string          `json:"taxonomy_error,omitempty"`
}

type Catalog struct {
	cfg              Config
	mu               sync.RWMutex
	refresh          chan struct{}
	db               *sql.DB
	stamp            string
	taxonomyStamp    string
	taxonomyBadStamp string
	taxonomyName     string
	taxonomy         map[string]map[string]string
	taxonomyError    string
}

const indexVersion = "5"

type record struct {
	key, fileID, path, code string
	size                    int64
}
type metadata struct{ title, author, language string }
type sourceDef struct {
	name, prefix string
	pathIndex    int
}

var sources = []sourceDef{
	{"入库.tsv", "", 8}, {"青空入库.tsv", "ja/", 6}, {"古籍入库.tsv", "zh/", 6},
	{"补录入库.tsv", "zh/", 6}, {"OA入库.tsv", "OA/", 6}, {"考试入库.tsv", "历年考试/", 6},
	{"本地试卷.tsv", "", 6}, {"分科入库.tsv", "分科教材/", 6}, {"简铭入库.tsv", "zh/", 6},
	{"白皮书入库.tsv", "zh/", 6}, {"个人书入库.tsv", "个人书待上架/", 6}, {"投书登记.tsv", "手工/", 6},
}

func New(cfg Config) *Catalog { return &Catalog{cfg: cfg, refresh: make(chan struct{}, 1)} }
func (c *Catalog) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db == nil {
		return nil
	}
	err := c.db.Close()
	c.db = nil
	return err
}
func configPath(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}

func (c *Catalog) Refresh(ctx context.Context) error {
	stamp, err := c.currentStamp()
	if err != nil {
		return err
	}
	taxonomyStamp, taxonomyCheckErr := currentTaxonomyStamp(c.cfg)
	if taxonomyCheckErr != nil {
		taxonomyStamp = "check-error:" + taxonomyCheckErr.Error()
	}
	c.mu.RLock()
	validTaxonomy := taxonomyStamp == c.taxonomyStamp && c.taxonomyError == ""
	badTaxonomy := taxonomyStamp == c.taxonomyBadStamp && c.taxonomyError != ""
	same := c.db != nil && stamp == c.stamp && (validTaxonomy || badTaxonomy)
	c.mu.RUnlock()
	if same {
		return nil
	}
	select {
	case c.refresh <- struct{}{}:
		defer func() { <-c.refresh }()
	case <-ctx.Done():
		return ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	validTaxonomy = taxonomyStamp == c.taxonomyStamp && c.taxonomyError == ""
	badTaxonomy = taxonomyStamp == c.taxonomyBadStamp && c.taxonomyError != ""
	if c.db != nil && stamp == c.stamp && (validTaxonomy || badTaxonomy) {
		return nil
	}
	loadTaxonomy := c.db == nil || (taxonomyStamp != c.taxonomyStamp && taxonomyStamp != c.taxonomyBadStamp) || (taxonomyStamp == c.taxonomyStamp && c.taxonomyError != "")
	var taxonomy taxonomyDocument
	if loadTaxonomy {
		if taxonomyCheckErr != nil {
			err = taxonomyCheckErr
		} else {
			observedStamp := taxonomyStamp
			taxonomy, taxonomyStamp, err = readTaxonomy(c.cfg)
			if err != nil {
				taxonomyStamp = observedStamp
			}
		}
		if err != nil {
			if c.taxonomyStamp == "" {
				return err
			}
			// A partially written or temporarily missing custom file must not
			// make the existing catalog unavailable. Keep serving the last valid
			// labels and expose a warning until a later refresh succeeds.
			c.taxonomyBadStamp = taxonomyStamp
			c.taxonomyError = err.Error()
			loadTaxonomy = false
		}
	}
	if c.db != nil && stamp == c.stamp {
		if loadTaxonomy {
			c.taxonomyStamp = taxonomyStamp
			c.taxonomyName = taxonomy.Name
			c.taxonomy = taxonomy.Labels
			c.taxonomyBadStamp = ""
			c.taxonomyError = ""
		}
		return nil
	}
	if storedStamp(c.cfg.IndexPath) != stamp || storedVersion(c.cfg.IndexPath) != indexVersion {
		for attempt := 0; attempt < 2; attempt++ {
			_, err = BuildContext(ctx, c.cfg)
			if err == nil || !errors.Is(err, errInputsChanged) {
				break
			}
		}
		if err != nil {
			return err
		}
		// The memory stamp must describe the bytes actually published. The inputs
		// may change again after BuildContext's final check and os.Rename.
		stamp = storedStamp(c.cfg.IndexPath)
		if stamp == "" {
			return errors.New("published index has no input stamp")
		}
	}
	db, err := openReadOnly(c.cfg.IndexPath)
	if err != nil {
		return err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return err
	}
	old := c.db
	c.db = db
	c.stamp = stamp
	if loadTaxonomy {
		c.taxonomyStamp = taxonomyStamp
		c.taxonomyName = taxonomy.Name
		c.taxonomy = taxonomy.Labels
		c.taxonomyBadStamp = ""
		c.taxonomyError = ""
	}
	if old != nil {
		_ = old.Close()
	}
	return nil
}

func storedVersion(path string) string {
	db, err := openReadOnly(path)
	if err != nil {
		return ""
	}
	defer db.Close()
	var value string
	if err := db.QueryRow("SELECT value FROM state WHERE key='format_version'").Scan(&value); err != nil {
		return ""
	}
	return value
}
func (c *Catalog) currentStamp() (string, error) {
	return inputSignature(c.cfg)
}

func inputPaths(cfg Config) map[string]string {
	paths := map[string]string{
		"manifest": configPath(cfg.LibraryDir, cfg.Manifest),
		"base":     configPath(cfg.MetadataDir, cfg.BaseTSV),
		"delta":    configPath(cfg.MetadataDir, cfg.DeltaTSV),
	}
	for _, source := range sources {
		paths["metadata/"+source.name] = filepath.Join(cfg.MetadataDir, source.name)
	}
	return paths
}

func inputSignature(cfg Config) (string, error) {
	root, err := os.Stat(cfg.LibraryDir)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("root=")
	b.WriteString(fileIdentity(root))
	paths := inputPaths(cfg)
	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		info, err := os.Stat(paths[name])
		b.WriteByte('\n')
		b.WriteString(name)
		b.WriteByte('=')
		if os.IsNotExist(err) {
			b.WriteString("missing")
			continue
		}
		if err != nil {
			return "", err
		}
		b.WriteString(fileIdentity(info))
	}
	return b.String(), nil
}
func openReadOnly(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(time.Minute)
	return db, nil
}
func storedStamp(path string) string {
	db, err := openReadOnly(path)
	if err != nil {
		return ""
	}
	defer db.Close()
	var value string
	if err := db.QueryRow("SELECT value FROM state WHERE key='list_stamp'").Scan(&value); err != nil {
		return ""
	}
	return value
}

func scanReader(reader io.Reader, visit func([]string) error) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 33)
		if len(fields) > 32 {
			continue
		}
		if err := visit(fields); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func scanReaderContext(ctx context.Context, reader io.Reader, visit func([]string) error) error {
	count := 0
	return scanReader(reader, func(row []string) error {
		count++
		if count%256 == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
		}
		return visit(row)
	})
}

const maxManifestBytes = 512 << 20

func fileIdentity(info os.FileInfo) string {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("%d:%d:%d:%d:%d:%d:%d", stat.Dev, stat.Ino, stat.Size, stat.Mtim.Sec, stat.Mtim.Nsec, stat.Ctim.Sec, stat.Ctim.Nsec)
	}
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
}

type buildInputs struct {
	ctx    context.Context
	files  []*os.File
	hashes map[string]string
}

func (b *buildInputs) open(path string, required bool) (*os.File, os.FileInfo, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) && !required {
		b.hashes[path] = "missing"
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	b.files = append(b.files, file)
	return file, info, nil
}

func (b *buildInputs) finish(path string, file *os.File, before os.FileInfo, hash string) error {
	after, err := file.Stat()
	if err != nil {
		return err
	}
	if fileIdentity(before) != fileIdentity(after) {
		return fmt.Errorf("%w：%s", errInputsChanged, path)
	}
	b.hashes[path] = hash
	return nil
}

func (b *buildInputs) scan(path string, required bool, visit func([]string) error) error {
	file, info, err := b.open(path, required)
	if err != nil || file == nil {
		return err
	}
	hash := sha256.New()
	if err := scanReaderContext(b.ctx, io.TeeReader(file, hash), visit); err != nil {
		return err
	}
	return b.finish(path, file, info, hex.EncodeToString(hash.Sum(nil)))
}

func (b *buildInputs) manifest(path string) ([]byte, error) {
	file, info, err := b.open(path, true)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	data, err := io.ReadAll(io.LimitReader(io.TeeReader(file, hash), maxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxManifestBytes {
		return nil, fmt.Errorf("馆藏清单超过 %d 字节", maxManifestBytes)
	}
	if err := b.finish(path, file, info, hex.EncodeToString(hash.Sum(nil))); err != nil {
		return nil, err
	}
	return data, nil
}

func (b *buildInputs) Close() {
	for _, file := range b.files {
		_ = file.Close()
	}
}

func (b *buildInputs) signature() string {
	paths := make([]string, 0, len(b.hashes))
	for path := range b.hashes {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var out strings.Builder
	for _, path := range paths {
		out.WriteString(path)
		out.WriteByte('=')
		out.WriteString(b.hashes[path])
		out.WriteByte('\n')
	}
	return out.String()
}

func Build(cfg Config) (map[string]int, error) {
	return BuildContext(context.Background(), cfg)
}

func BuildContext(ctx context.Context, cfg Config) (map[string]int, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stamp, err := inputSignature(cfg)
	if err != nil {
		return nil, err
	}
	inputs := &buildInputs{ctx: ctx, hashes: map[string]string{}}
	defer inputs.Close()
	if err := os.MkdirAll(filepath.Dir(cfg.IndexPath), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(cfg.IndexPath), ".馆藏索引-*.sqlite")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return nil, err
	}
	db, err := sql.Open("sqlite", tmpPath)
	if err != nil {
		os.Remove(tmpPath)
		return nil, err
	}
	db.SetMaxOpenConns(1)
	success := false
	defer func() {
		db.Close()
		if !success {
			os.Remove(tmpPath)
		}
	}()
	_, err = db.ExecContext(ctx, `PRAGMA journal_mode=delete;PRAGMA synchronous=off;
	CREATE TABLE books(id TEXT PRIMARY KEY,source_key TEXT UNIQUE NOT NULL,path TEXT UNIQUE NOT NULL,title TEXT NOT NULL,author TEXT NOT NULL,language TEXT NOT NULL,category TEXT NOT NULL,code TEXT NOT NULL,format TEXT NOT NULL,size INTEGER NOT NULL,search_title TEXT NOT NULL,search_author TEXT NOT NULL,search_path TEXT NOT NULL,search_code TEXT NOT NULL);
	CREATE INDEX idx_books_title ON books(title);CREATE TABLE state(key TEXT PRIMARY KEY,value TEXT NOT NULL);`)
	if err != nil {
		return nil, err
	}
	// 兼容三种编目表。四列为 sha256、NAS文件号、在架路径、分类号；
	// 六列为来源键、在架路径、sha256、分类号及两个附加字段；
	// 当前正式八列为 原始来源键、原在架路径、在架路径、sha256、大小、inode、分类号、类目名。
	records := map[string]record{} // key = 在架相对路径
	baseKeyPath := map[string]string{}
	for _, name := range []string{cfg.BaseTSV, cfg.DeltaTSV} {
		err = inputs.scan(configPath(cfg.MetadataDir, name), true, func(row []string) error {
			if len(row) != 4 && len(row) != 6 && len(row) != 8 {
				return nil
			}
			r := record{key: row[0], fileID: row[1], path: row[2], code: row[3]}
			if len(row) == 6 {
				if row[1] == "" {
					return nil
				}
				r = record{key: row[0], fileID: nasFileID(row[1]), path: row[1], code: row[3]}
			} else if len(row) == 8 {
				if row[2] == "" {
					return nil
				}
				size, parseErr := strconv.ParseInt(row[4], 10, 64)
				if parseErr != nil {
					return fmt.Errorf("编目大小无效：%s", row[2])
				}
				r.size = size
				r.code = row[6]
				r.fileID = nasFileID(row[2])
			}
			if !validBookPath(r.path) {
				return nil
			}
			if previous, ok := baseKeyPath[row[0]]; ok {
				delete(records, previous)
			}
			if previous, ok := records[r.path]; ok && previous.key != row[0] {
				return fmt.Errorf("编目路径重复：%s", r.path)
			}
			baseKeyPath[row[0]] = r.path
			records[r.path] = r
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	expected := map[string]struct{}{}
	manifest, err := inputs.manifest(configPath(cfg.LibraryDir, cfg.Manifest))
	if err != nil {
		return nil, err
	}
	err = scanReaderContext(ctx, bytes.NewReader(manifest), func(row []string) error {
		path := strings.TrimSpace(row[0])
		if strings.HasPrefix(path, "藏书/") {
			path = strings.TrimPrefix(path, "藏书/")
			if validBookPath(path) {
				expected[path] = struct{}{}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 清单是最终的在架集合。base 尚未收录的书也要进入索引；
	// 元数据稍后再按路径补齐书名、作者和真实 sha256。
	for path := range expected {
		if _, ok := records[path]; !ok {
			records[path] = record{key: "path:" + path, fileID: nasFileID(path), path: path, code: topLevelCode(path)}
		}
	}
	// 编目表可能保留已下架书的历史记录；清单才是当前在架集合。
	for path := range records {
		if _, ok := expected[path]; !ok {
			delete(records, path)
		}
	}
	keyToPath := make(map[string]string, len(records))
	needByFileID := map[string]string{}
	ambiguousFileIDs := map[string]bool{}
	for path, r := range records {
		keyToPath[r.key] = path
		if _, exists := keyToPath[path]; !exists {
			keyToPath[path] = path
		}
		if strings.HasPrefix(r.key, "path:") && r.fileID != "" {
			if _, exists := needByFileID[r.fileID]; exists {
				ambiguousFileIDs[r.fileID] = true
			} else {
				needByFileID[r.fileID] = path
			}
		}
	}
	metadataByKey := map[string]metadata{}
	for _, source := range sources {
		path := filepath.Join(cfg.MetadataDir, source.name)
		err = inputs.scan(path, false, func(row []string) error {
			if len(row) <= source.pathIndex {
				return nil
			}
			sourceKey := source.prefix + row[source.pathIndex]
			path, ok := keyToPath[sourceKey]
			if !ok && !ambiguousFileIDs[nasFileID(sourceKey)] {
				path, ok = needByFileID[nasFileID(sourceKey)]
			}
			r, ok := records[path]
			if !ok {
				return nil
			}
			if _, ok := metadataByKey[r.key]; ok {
				return nil
			}
			var m metadata
			if source.pathIndex == 8 {
				if len(row) < 9 {
					return nil
				}
				m = metadata{title: row[4], author: row[5], language: row[3]}
			} else if source.prefix == "OA/" || source.prefix == "历年考试/" || source.prefix == "分科教材/" || source.name == "本地试卷.tsv" || source.name == "个人书入库.tsv" || source.name == "投书登记.tsv" {
				if len(row) < 9 {
					return nil
				}
				m = metadata{title: row[3], author: row[2], language: row[8]}
			} else {
				if len(row) < 7 {
					return nil
				}
				m = metadata{title: row[3], author: row[2], language: strings.TrimSuffix(source.prefix, "/")}
				if len(m.language) > 2 {
					m.language = m.language[:2]
				}
			}
			metadataByKey[r.key] = m
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	paths := make([]string, 0, len(records))
	for path := range records {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("INSERT INTO books(id,source_key,path,title,author,language,category,code,format,size,search_title,search_author,search_path,search_code) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	seenPaths := map[string]struct{}{}
	for _, path := range paths {
		r := records[path]
		if _, ok := expected[r.path]; !ok {
			return nil, fmt.Errorf("馆藏清单与编目记录不一致：多余记录 %s", r.path)
		}
		if _, ok := seenPaths[r.path]; ok {
			return nil, fmt.Errorf("馆藏清单与编目记录不一致：重复路径 %s", r.path)
		}
		seenPaths[r.path] = struct{}{}
		key := r.key
		m := metadataByKey[key]
		m.title = truncateRunes(m.title, 2048)
		m.author = truncateRunes(m.author, 2048)
		m.language = truncateRunes(m.language, 32)
		title := m.title
		if title == "" {
			title = fallbackTitle(r.path)
		}
		category := r.path
		if i := strings.Index(category, "/"); i >= 0 {
			category = category[:i]
		}
		digest := sha256.Sum256([]byte(r.path))
		id := hex.EncodeToString(digest[:])[:24]
		format := strings.TrimPrefix(strings.ToLower(filepath.Ext(r.path)), ".")
		title = truncateRunes(title, 2048)
		category = truncateRunes(category, 256)
		code := truncateRunes(r.code, 64)
		format = truncateRunes(format, 16)
		if _, err := stmt.ExecContext(ctx, id, key, r.path, title, m.author, m.language, category, code, format, r.size, searchTokens(title), searchTokens(m.author), searchTokens(r.path), searchTokens(code)); err != nil {
			return nil, err
		}
	}
	if len(seenPaths) != len(expected) {
		return nil, fmt.Errorf("馆藏清单与编目记录不一致：清单%d项，可编目%d项", len(expected), len(seenPaths))
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO state VALUES('list_stamp',?)", stamp); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO state VALUES('input_hashes',?)", inputs.signature()); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO state VALUES('format_version',?)", indexVersion); err != nil {
		return nil, err
	}
	updated := time.Now().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, "INSERT INTO state VALUES('updated',?)", updated); err != nil {
		return nil, err
	}
	if err := stmt.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := db.Close(); err != nil {
		return nil, err
	}
	if buildHook != nil {
		buildHook("beforePublish")
	}
	current, err := inputSignature(cfg)
	if err != nil {
		return nil, err
	}
	if current != stamp {
		return nil, errInputsChanged
	}
	if err := os.Rename(tmpPath, cfg.IndexPath); err != nil {
		return nil, err
	}
	success = true
	if buildHook != nil {
		buildHook("afterPublish")
	}
	return map[string]int{"expected": len(expected), "indexed": len(seenPaths)}, nil
}

func validBookPath(path string) bool {
	return path != "" && len(path) <= 4096 && utf8.ValidString(path) && !strings.ContainsRune(path, 0) && !filepath.IsAbs(path) && filepath.Clean(path) == path && path != ".." && !strings.HasPrefix(path, "../")
}

func truncateRunes(value string, limit int) string {
	value = strings.ToValidUTF8(value, "�")
	runes := []rune(value)
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes)
}

func searchTokens(value string) string {
	var out strings.Builder
	token := make([]rune, 0, 48)
	count := 0
	flush := func() {
		if len(token) == 0 || count >= 8 {
			return
		}
		if count > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(string(token))
		count++
		token = token[:0]
	}
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if len(token) < 48 {
				token = append(token, r)
			}
			continue
		}
		flush()
		if count >= 8 {
			break
		}
	}
	flush()
	return out.String()
}

var trailingTag = regexp.MustCompile(`\s+\[[A-Za-z][A-Za-z0-9./-]+\]$`)

func fallbackTitle(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return trailingTag.ReplaceAllString(name, "")
}

var fileIDPattern = regexp.MustCompile(`\[([A-Za-z][A-Za-z0-9./-]+)\]`)

func nasFileID(path string) string {
	match := fileIDPattern.FindStringSubmatch(filepath.Base(path))
	if len(match) == 2 {
		return match[1]
	}
	return ""
}

func topLevelCode(path string) string {
	top := strings.SplitN(path, "/", 2)[0]
	for _, r := range top {
		if r >= 'A' && r <= 'Z' {
			return string(r)
		}
		return "?"
	}
	return "?"
}

func (c *Catalog) Search(ctx context.Context, query string, limit, offset int) (SearchResult, error) {
	return c.SearchInCategory(ctx, query, "", limit, offset)
}

func (c *Catalog) SearchInCategory(ctx context.Context, query, category string, limit, offset int) (SearchResult, error) {
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	if err := c.Refresh(ctx); err != nil {
		return SearchResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	terms := strings.Fields(strings.ToLower(truncateRunes(query, 80)))
	clauses := make([]string, 0, len(terms)+1)
	params := make([]any, 0, len(terms)*4+3)
	for _, term := range terms {
		// search_* is a bounded prefix cache. The display columns retain the
		// complete title/path, so long Chinese titles and deep paths remain searchable.
		clauses = append(clauses, "(instr(search_title,?) OR instr(search_author,?) OR instr(search_path,?) OR instr(search_code,?) OR instr(lower(title),?) OR instr(lower(author),?) OR instr(lower(path),?))")
		params = append(params, term, term, term, term, term, term, term)
	}
	if category != "" {
		clauses = append(clauses, "category=?")
		params = append(params, category)
	}
	where := ""
	if len(clauses) > 0 {
		where = " WHERE " + strings.Join(clauses, " AND ")
	}
	var result SearchResult
	result.Items = []Book{}
	result.Taxonomy = c.taxonomyName
	result.TaxonomyRevision = c.taxonomyStamp
	result.TaxonomyError = c.taxonomyError
	if err := c.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM books"+where, params...).Scan(&result.Total); err != nil {
		return SearchResult{}, err
	}
	rank := strings.ToLower(truncateRunes(strings.TrimSpace(query), 80))
	queryParams := append([]any{}, params...)
	queryParams = append(queryParams, rank, limit, offset)
	rows, err := c.db.QueryContext(ctx, `SELECT id,title,author,language,path,category,code,format,size FROM books`+where+` ORDER BY CASE instr(lower(title),?) WHEN 1 THEN 0 WHEN 0 THEN 1 ELSE 2 END,title LIMIT ? OFFSET ?`, queryParams...)
	if err != nil {
		return SearchResult{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var b Book
		if err := rows.Scan(&b.ID, &b.Title, &b.Author, &b.Language, &b.Path, &b.Category, &b.Code, &b.Format, &b.Size); err != nil {
			return SearchResult{}, err
		}
		labels := c.taxonomy[b.Code]
		if len(labels) == 0 {
			labels = c.taxonomy[b.Category]
		}
		b.CategoryLabels = cloneLabels(labels)
		result.Items = append(result.Items, b)
	}
	if err := rows.Err(); err != nil {
		return SearchResult{}, err
	}
	if err := c.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM books").Scan(&result.Indexed); err != nil {
		return SearchResult{}, err
	}
	if err := c.db.QueryRowContext(ctx, "SELECT value FROM state WHERE key='updated'").Scan(&result.Updated); err != nil {
		return SearchResult{}, err
	}
	return result, nil
}

func (c *Catalog) Categories(ctx context.Context) (CategoryResult, error) {
	if err := c.Refresh(ctx); err != nil {
		return CategoryResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	rows, err := c.db.QueryContext(ctx, "SELECT category,COUNT(*) FROM books GROUP BY category ORDER BY category")
	if err != nil {
		return CategoryResult{}, err
	}
	defer rows.Close()
	result := CategoryResult{Items: []CategoryCount{}, Taxonomy: c.taxonomyName, TaxonomyRevision: c.taxonomyStamp, TaxonomyError: c.taxonomyError}
	for rows.Next() {
		var item CategoryCount
		if err := rows.Scan(&item.Name, &item.Count); err != nil {
			return CategoryResult{}, err
		}
		item.Labels = cloneLabels(c.taxonomy[item.Name])
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}

func (c *Catalog) OpenBook(ctx context.Context, id string) (BookFile, error) {
	if !bookID.MatchString(id) {
		return BookFile{}, ErrNotFound
	}
	if err := c.Refresh(ctx); err != nil {
		return BookFile{}, err
	}
	c.mu.RLock()
	var relative string
	err := c.db.QueryRowContext(ctx, "SELECT path FROM books WHERE id=?", id).Scan(&relative)
	c.mu.RUnlock()
	if errors.Is(err, sql.ErrNoRows) {
		return BookFile{}, ErrNotFound
	}
	if err != nil {
		return BookFile{}, err
	}
	return openWithinRoot(c.cfg.LibraryDir, relative)
}

func openWithinRoot(root, relative string) (BookFile, error) {
	if relative == "" || filepath.IsAbs(relative) {
		return BookFile{}, ErrNotFound
	}
	clean := filepath.Clean(filepath.FromSlash(relative))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return BookFile{}, ErrNotFound
	}
	// 只解析用户明确选择的根目录软链接；根目录以下任何软链接都拒绝。
	rootFD, err := unix.Open(root, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return BookFile{}, ErrNotFound
	}
	defer unix.Close(rootFD)
	fd, err := openBeneath(rootFD, clean)
	if err != nil {
		return BookFile{}, ErrNotFound
	}
	file := os.NewFile(uintptr(fd), clean)
	if file == nil {
		_ = unix.Close(fd)
		return BookFile{}, ErrNotFound
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return BookFile{}, ErrNotFound
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return BookFile{}, ErrNotFound
	}
	return BookFile{Name: filepath.Base(clean), File: file, Info: info}, nil
}

func openBeneath(rootFD int, relative string) (int, error) {
	how := unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS,
	}
	fd, err := openat2Syscall(rootFD, relative, &how)
	if err != unix.ENOSYS && err != unix.EINVAL {
		return fd, err
	}
	// 旧内核回退：逐级 openat + O_NOFOLLOW，仍不做“先校验路径再打开”。
	parts := strings.Split(relative, string(filepath.Separator))
	dirFD := rootFD
	closeDir := false
	defer func() {
		if closeDir {
			_ = unix.Close(dirFD)
		}
	}()
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			return -1, unix.EINVAL
		}
		last := i == len(parts)-1
		flags := unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
		if last {
			flags = unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC
		}
		fd, err := unix.Openat(dirFD, part, flags, 0)
		if err != nil {
			return -1, err
		}
		if last {
			return fd, nil
		}
		if closeDir {
			_ = unix.Close(dirFD)
		}
		dirFD = fd
		closeDir = true
	}
	return -1, unix.EINVAL
}

var openat2Syscall = unix.Openat2
