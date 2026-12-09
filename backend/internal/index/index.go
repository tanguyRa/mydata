// Package index is the index (CONTEXT.md): a local, derived projection of
// the item model in SQLite, used by find and tags. It is never replicated
// and always rebuildable from the item model: deleting its directory loses
// nothing.
//
// Find terms (ANDed):
//   - tag:<path>   matches a tag equal to <path> or below it (`tag:work`
//     matches `work` and `work/clientA`, not `workshop`)
//   - <key>:<value> matches that exact key:value tag, user or system
//     (`client:acme`, `type:markdown`, `ext:pdf`)
//   - links-to:<id>[/<type>]    items with a link to <id>
//   - linked-from:<id>[/<type>] items <id> links to
//   - linked:<id>[/<type>]      either direction
//     The optional /<type> keeps only links of that type
//     (`linked:01J.../attachment-of`); IDs hold no `/`.
//
// Tag terms are normalised like tags (package tag) and matched literally
// and case-sensitively; link terms match the ID and type exactly.
//
// Storage: one SQLite database, index.db, in the index directory (pure-Go
// driver modernc.org/sqlite). Schema (version in meta; a database with
// another version is dropped and recreated empty, to be refilled):
//
//	meta(key, value)             schema version, log position of the content
//	items(rowid, id, name, content_type, size, event_date, created)
//	item_tags(tag, item, system) one row per tag an item carries
//	links(src, dst, type)        one row per link, by item ID
//
// items keeps an integer rowid so a full-text table can later use it as an
// external-content key; dates are Unix nanoseconds so filters can compare
// ranges; item_tags is keyed by (tag, item) so a hierarchical term is one
// range scan (`tag = p OR p/ <= tag < p0`, `0` being the byte after `/`).
package index

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/tag"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// schemaVersion is bumped whenever the schema changes; the index is then
// rebuilt rather than migrated.
const schemaVersion = "2"

const fileName = "index.db"

// ErrInvalidTerm is returned by Find for a term it cannot parse.
var ErrInvalidTerm = errors.New("invalid find term")

// TagCount is one tag and the number of items carrying it.
type TagCount struct {
	Tag    string
	Count  int
	System bool // a system tag
}

// Index is an opened index.
type Index struct {
	db *sql.DB
}

const schema = `
CREATE TABLE meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
) WITHOUT ROWID;
CREATE TABLE items (
	rowid        INTEGER PRIMARY KEY,
	id           TEXT NOT NULL UNIQUE,
	name         TEXT NOT NULL,
	content_type TEXT NOT NULL,
	size         INTEGER NOT NULL,
	event_date   INTEGER NOT NULL,
	created      INTEGER NOT NULL
);
CREATE TABLE item_tags (
	tag    TEXT NOT NULL,
	item   INTEGER NOT NULL REFERENCES items(rowid) ON DELETE CASCADE,
	system INTEGER NOT NULL,
	PRIMARY KEY (tag, item)
) WITHOUT ROWID;
CREATE INDEX item_tags_item ON item_tags(item);
CREATE TABLE links (
	src  TEXT NOT NULL,
	dst  TEXT NOT NULL,
	type TEXT NOT NULL,
	PRIMARY KEY (src, dst, type)
) WITHOUT ROWID;
CREATE INDEX links_dst ON links(dst, src);
`

// Open opens the index stored in dir, creating dir and an empty index if
// needed. An index it cannot read, or of another schema version, is
// replaced by an empty one.
func Open(dir string) (*Index, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("index: create directory: %w", err)
	}
	path := filepath.Join(dir, fileName)
	if ix, err := open(path); err == nil {
		version, err := ix.meta("schema")
		if err == nil && version == schemaVersion {
			return ix, nil
		}
		ix.Close()
	}
	// A new, outdated or unreadable (corrupt) index: start over, it is
	// derived data.
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("index: remove outdated index: %w", err)
		}
	}
	ix, err := open(path)
	if err != nil {
		return nil, err
	}
	if err := ix.create(); err != nil {
		ix.Close()
		return nil, err
	}
	return ix, nil
}

func open(path string) (*Index, error) {
	// A file: URI, so the path is escaped (it may hold `?` or `#`).
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("index: open: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("index: open: %w", err)
	}
	return &Index{db: db}, nil
}

func (ix *Index) create() error {
	tx, err := ix.db.Begin()
	if err != nil {
		return fmt.Errorf("index: create: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema); err != nil {
		return fmt.Errorf("index: create: %w", err)
	}
	if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES ('schema', ?)`, schemaVersion); err != nil {
		return fmt.Errorf("index: create: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("index: create: %w", err)
	}
	return nil
}

// meta returns a meta value, empty when unset or when the database has no
// schema yet.
func (ix *Index) meta(key string) (string, error) {
	var exists int
	if err := ix.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'meta'`).Scan(&exists); err != nil {
		return "", fmt.Errorf("index: read meta: %w", err)
	}
	if exists == 0 {
		return "", nil
	}
	var v string
	err := ix.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("index: read meta: %w", err)
	}
	return v, nil
}

// Close releases the index.
func (ix *Index) Close() error { return ix.db.Close() }

// Replace makes the index hold exactly items, dropping anything else.
func (ix *Index) Replace(items []item.Item) error { return ix.ReplaceAt(items, "") }

// ReplaceAt is Replace, also recording, in the same transaction, the
// position of the operation log the items were rebuilt from (see Position).
func (ix *Index) ReplaceAt(items []item.Item, position string) error {
	tx, err := ix.db.Begin()
	if err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM links`, `DELETE FROM item_tags`, `DELETE FROM items`} {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("index: replace: %w", err)
		}
	}
	insItem, err := tx.Prepare(`INSERT INTO items(id, name, content_type, size, event_date, created) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	defer insItem.Close()
	insTag, err := tx.Prepare(`INSERT OR IGNORE INTO item_tags(tag, item, system) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	defer insTag.Close()
	insLink, err := tx.Prepare(`INSERT OR IGNORE INTO links(src, dst, type) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	defer insLink.Close()
	for _, it := range items {
		res, err := insItem.Exec(it.ID, it.Name, it.ContentType, it.Current().Size, it.EventDate.UnixNano(), it.Created.UnixNano())
		if err != nil {
			return fmt.Errorf("index: replace %s: %w", it.ID, err)
		}
		rowid, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("index: replace %s: %w", it.ID, err)
		}
		for _, list := range []struct {
			tags   []string
			system bool
		}{{it.Tags, false}, {it.SystemTags, true}} {
			for _, t := range list.tags {
				if _, err := insTag.Exec(t, rowid, list.system); err != nil {
					return fmt.Errorf("index: replace %s: %w", it.ID, err)
				}
			}
		}
		for _, l := range it.LinksOut {
			if _, err := insLink.Exec(l.From, l.To, l.Type); err != nil {
				return fmt.Errorf("index: replace %s: %w", it.ID, err)
			}
		}
	}
	if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES ('position', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, position); err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	return nil
}

// Position is the operation log position recorded by the last ReplaceAt;
// empty for a new index. What a position is belongs to the caller, which
// compares it with the log's to tell whether the index is up to date.
func (ix *Index) Position() (string, error) { return ix.meta("position") }

// Find returns the IDs of the items matching every term, sorted.
func (ix *Index) Find(terms []string) ([]string, error) {
	var where []string
	var args []any
	for _, term := range terms {
		cond, a, err := parseTerm(term)
		if err != nil {
			return nil, err
		}
		where = append(where, cond)
		args = append(args, a...)
	}
	q := `SELECT id FROM items`
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, ` AND `)
	}
	q += ` ORDER BY id`
	rows, err := ix.db.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("index: find: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("index: find: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("index: find: %w", err)
	}
	return ids, nil
}

// parseTerm turns a find term into an SQL condition on items, with its
// arguments.
func parseTerm(term string) (string, []any, error) {
	if cond, args, ok, err := parseLinkTerm(term); ok {
		return cond, args, err
	}
	const has = `EXISTS (SELECT 1 FROM item_tags t WHERE t.item = items.rowid AND `
	if path, ok := strings.CutPrefix(strings.TrimSpace(term), tag.KeyTag+":"); ok {
		p, err := tag.Normalize(path)
		if err != nil {
			return "", nil, fmt.Errorf("%w %q: %v", ErrInvalidTerm, term, err)
		}
		return has + `(t.tag = ? OR (t.tag >= ? AND t.tag < ?)))`, []any{p, p + "/", p + "0"}, nil
	}
	t, err := tag.Normalize(term)
	if err != nil {
		return "", nil, fmt.Errorf("%w %q: %v", ErrInvalidTerm, term, err)
	}
	if !strings.Contains(t, ":") {
		return "", nil, fmt.Errorf("%w %q: use tag:%s for a tag, or key:value", ErrInvalidTerm, term, t)
	}
	return has + `t.tag = ?)`, []any{t}, nil
}

// Link term keys.
const (
	keyLinked     = "linked"
	keyLinksTo    = "links-to"
	keyLinkedFrom = "linked-from"
)

// parseLinkTerm parses a links-to:, linked-from: or linked: term; ok is
// false for any other term.
func parseLinkTerm(term string) (cond string, args []any, ok bool, err error) {
	key, value, _ := strings.Cut(strings.TrimSpace(term), ":")
	switch key {
	case keyLinked, keyLinksTo, keyLinkedFrom:
	default:
		return "", nil, false, nil
	}
	id, typ, typed := strings.Cut(value, "/")
	if id == "" {
		return "", nil, true, fmt.Errorf("%w %q: %s: needs an item ID", ErrInvalidTerm, term, key)
	}
	if typed {
		if typ, err = item.NormalizeLinkType(typ); err != nil {
			return "", nil, true, fmt.Errorf("%w %q: %v", ErrInvalidTerm, term, err)
		}
	}
	// One direction: this item is `self` and `other` is the given ID.
	dir := func(self, other string) string {
		c := `EXISTS (SELECT 1 FROM links l WHERE l.` + self + ` = items.id AND l.` + other + ` = ?`
		args = append(args, id)
		if typed {
			c += ` AND l.type = ?`
			args = append(args, typ)
		}
		return c + `)`
	}
	switch key {
	case keyLinksTo:
		cond = dir("src", "dst")
	case keyLinkedFrom:
		cond = dir("dst", "src")
	default:
		cond = `(` + dir("src", "dst") + ` OR ` + dir("dst", "src") + `)`
	}
	return cond, args, true, nil
}

// Tags lists every tag carried by at least one item, with its item count,
// sorted by tag.
func (ix *Index) Tags() ([]TagCount, error) {
	rows, err := ix.db.Query(`SELECT tag, count(*), max(system) FROM item_tags GROUP BY tag ORDER BY tag`)
	if err != nil {
		return nil, fmt.Errorf("index: tags: %w", err)
	}
	defer rows.Close()
	var out []TagCount
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count, &tc.System); err != nil {
			return nil, fmt.Errorf("index: tags: %w", err)
		}
		out = append(out, tc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("index: tags: %w", err)
	}
	return out, nil
}
