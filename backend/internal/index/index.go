// Package index is the index (CONTEXT.md): a local, derived projection of
// the item model in SQLite, used by find and tags. It is never replicated
// and always rebuildable from the item model: deleting its directory loses
// nothing.
//
// Queries run a parsed filter (package query) as one SQL statement. Terms:
//   - tag:<path>   matches a tag equal to <path> or below it (`tag:work`
//     matches `work` and `work/clientA`, not `workshop`)
//   - <key>:<value> matches that exact key:value tag, user or system
//     (`client:acme`, `type:markdown`, `ext:pdf`)
//   - date: matches the event date (items.event_date) in a range
//   - links-to:<id>[/<type>]    items with a link to <id>
//   - linked-from:<id>[/<type>] items <id> links to
//   - linked:<id>[/<type>]      either direction
//     The optional /<type> keeps only links of that type
//     (`linked:01J.../attachment-of`); IDs hold no `/`.
//
// Keys with their own meaning are dispatched through termConditions;
// full-text terms are not run yet (ErrInvalidTerm).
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
//	                             indexed on event_date for date: ranges
//	item_tags(tag, item, system) one row per tag an item carries
//	links(src, dst, type)        one row per link, by item ID
//
// items keeps an integer rowid so a full-text table can later use it as an
// external-content key; dates are Unix seconds (rounded down; nanoseconds
// would only hold years 1678 to 2262) so filters can compare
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
	"github.com/tanguy/mydata/backend/internal/query"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// schemaVersion is bumped whenever the schema changes; the index is then
// rebuilt rather than migrated.
// 2: the links table.
// 3: the items_event_date index (date: terms); dates in Unix seconds.
const schemaVersion = "3"

const fileName = "index.db"

// ErrInvalidTerm is returned by Query and Find for a term they cannot run.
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
CREATE INDEX items_event_date ON items(event_date);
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
		res, err := insItem.Exec(it.ID, it.Name, it.ContentType, it.Current().Size, unixSeconds(it.EventDate), unixSeconds(it.Created))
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

// Find returns the IDs of the items matching every term, sorted: each
// term is one `key:value` term of the filter language (Query); a term
// without a key is an error wrapping ErrInvalidTerm.
func (ix *Index) Find(terms []string) ([]string, error) {
	and := make(query.And, 0, len(terms))
	for _, term := range terms {
		k, v, ok := strings.Cut(strings.TrimSpace(term), ":")
		if !ok {
			and = append(and, query.Text{Value: term})
			continue
		}
		and = append(and, query.Term{Key: k, Value: v})
	}
	return ix.Query(and)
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

// Doc is an item with its searchable text (package extract); Text is empty
// for an item with no text.
type Doc struct {
	Item item.Item
	Text string
}

// Hit is one item found by Search, with a short snippet of its text around
// the match of the full-text terms; Snippet is empty when the query has no
// full-text term.
type Hit struct {
	ID      string
	Snippet string
}

// ReplaceDocs is ReplaceAt for items with their text: afterwards the index
// holds exactly docs, their text searchable by full-text terms.
func (ix *Index) ReplaceDocs(docs []Doc, position string) error {
	// RED stub: the text is dropped.
	items := make([]item.Item, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.Item)
	}
	return ix.ReplaceAt(items, position)
}

// Search returns the items matching every term, sorted by ID, each with a
// snippet. Besides the tag terms of Find, a bare word is a full-text term
// and a term holding a space, or wrapped in double quotes, is a phrase.
func (ix *Index) Search(terms []string) ([]Hit, error) {
	// RED stub: tag terms only, no snippet.
	ids, err := ix.Find(terms)
	if err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(ids))
	for _, id := range ids {
		hits = append(hits, Hit{ID: id})
	}
	return hits, nil
}
