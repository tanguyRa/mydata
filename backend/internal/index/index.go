// Package index is the index (CONTEXT.md): a local, derived projection of
// the item model in SQLite, used by find and tags. It is never replicated
// and always rebuildable from the item model: deleting its directory loses
// nothing.
//
// Queries run a parsed filter (package query) as one SQL statement. Terms:
//   - tag:<path>   matches a tag equal to <path> or below it (`tag:work`
//     matches `work` and `work/clientA`, not `workshop`)
//   - <key>:<value> matches that exact key:value tag, user, derived or
//     system
//     (`client:acme`, `type:markdown`, `ext:pdf`)
//   - date: matches the event date (items.event_date) in a range
//   - links-to:<id>[/<type>]    items with a link to <id>
//   - linked-from:<id>[/<type>] items <id> links to
//   - linked:<id>[/<type>]      either direction
//     The optional /<type> keeps only links of that type
//     (`linked:01J.../attachment-of`); IDs hold no `/`.
//   - column:<name> matches CSVs with a column of that name (case-
//     insensitive, surrounding spaces ignored)
//   - rows:[op]N matches CSVs by data row count, op one of > >= < <= or
//     none (equal); items that are not parsed CSVs have no row count and
//     match no rows: term (so -rows:... takes them in)
//   - a bare word or a "quoted phrase" (query.Text) matches the item's
//     text (Doc.Text), case-insensitively and ignoring diacritics; a
//     phrase matches its words adjacent and in order. The value is always
//     taken literally: full-text engine syntax in it (NEAR, *, ^, quotes)
//     is not interpreted.
//
// Keys with their own meaning are dispatched through termConditions.
//
// Tag terms are normalised like tags (package tag) and matched literally
// and case-sensitively; link terms match the ID and type exactly.
//
// Storage: one SQLite database, index.db, in the index directory (pure-Go
// driver modernc.org/sqlite). Schema (version in meta; a database with
// another version is dropped and recreated empty, to be refilled):
//
//	meta(key, value)             schema version, log position of the content
//	items(rowid, id, name, content_type, size, event_date, created, text,
//	      text_key, fingerprint, rows)
//	                             indexed on event_date for date: ranges;
//	                             text is NULL for an item without text;
//	                             text_key names what text was derived from
//	                             and fingerprint the other columns, tags
//	                             and links (Sync), NULL when unknown
//	item_text                    FTS5 over items.text: external content,
//	                             keyed by items.rowid, unicode61 tokenizer
//	                             (case folding, diacritics removed)
//	item_tags(tag, item, system) one row per tag an item carries (user,
//	                             derived or system; system is 1 only for
//	                             system tags)
//	links(src, dst, type)        one row per link, by item ID
//	item_columns(name, item)     one row per column of a CSV's header,
//	                             the name lowercased and trimmed; items.rows
//	                             is its row count (NULL for an item that is
//	                             not a parsed CSV)
//
// items keeps an integer rowid so the full-text table uses it as its
// external-content key (the text is stored once, in items); dates are Unix seconds (rounded down; nanoseconds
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
// 4: items.text and the item_text full-text table.
// 5: items.text_key and items.fingerprint (incremental Sync).
// 6: items.rows and item_columns (CSV tables: column: and rows: terms).
// 7: derived tags (item_tags, system 0) alongside CSV tables.
const schemaVersion = "7"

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
	created      INTEGER NOT NULL,
	text         TEXT,
	text_key     TEXT,
	fingerprint  TEXT,
	rows         INTEGER
);
CREATE VIRTUAL TABLE item_text USING fts5(
	text,
	content = 'items',
	content_rowid = 'rowid',
	tokenize = 'unicode61 remove_diacritics 2'
);
CREATE TABLE item_tags (
	tag    TEXT NOT NULL,
	item   INTEGER NOT NULL REFERENCES items(rowid) ON DELETE CASCADE,
	system INTEGER NOT NULL,
	PRIMARY KEY (tag, item)
) WITHOUT ROWID;
CREATE INDEX item_tags_item ON item_tags(item);
CREATE TABLE item_columns (
	name TEXT NOT NULL,
	item INTEGER NOT NULL REFERENCES items(rowid) ON DELETE CASCADE,
	PRIMARY KEY (name, item)
) WITHOUT ROWID;
CREATE INDEX item_columns_item ON item_columns(item);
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
	// Transactions are IMMEDIATE: every one writes, so it takes the write
	// lock up front rather than failing to upgrade a read under another
	// process's write.
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate"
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

// Replace makes the index hold exactly items, without text, dropping
// anything else.
func (ix *Index) Replace(items []item.Item) error { return ix.ReplaceAt(items, "") }

// ReplaceAt is Replace, also recording, in the same transaction, the
// position of the operation log the items were rebuilt from (see Position).
func (ix *Index) ReplaceAt(items []item.Item, position string) error {
	docs := make([]Doc, len(items))
	for i, it := range items {
		docs[i] = Doc{Item: it}
	}
	return ix.ReplaceDocs(docs, position)
}

// Doc is an item with its searchable text (package extract); Text is empty
// for an item with no text.
type Doc struct {
	Item item.Item
	Text string
}

// ReplaceDocs is ReplaceAt for items with their text: afterwards the index
// holds exactly docs, their text searchable by full-text terms. It records
// no text keys, so a later Sync re-derives every item.
func (ix *Index) ReplaceDocs(docs []Doc, position string) error {
	tx, err := ix.db.Begin()
	if err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	defer tx.Rollback()
	for _, q := range []string{`INSERT INTO item_text(item_text) VALUES ('delete-all')`, `DELETE FROM links`, `DELETE FROM item_tags`, `DELETE FROM item_columns`, `DELETE FROM items`} {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("index: replace: %w", err)
		}
	}
	w, err := newWriter(tx)
	if err != nil {
		return fmt.Errorf("index: replace: %w", err)
	}
	defer w.close()
	for _, d := range docs {
		if err := w.insert(d.Item, d.Text, nil, nil); err != nil {
			return fmt.Errorf("index: replace %s: %w", d.Item.ID, err)
		}
	}
	if err := setPosition(tx, position); err != nil {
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
// without a key is a full-text word or phrase (query.Text).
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
