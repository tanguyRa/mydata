package index

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/tanguy/mydata/backend/internal/item"
)

// Texts gives Sync the text of items, on demand.
type Texts interface {
	// Key names what the text of it derives from (say its content type and
	// its current version's chunks): two calls with equal keys must give
	// equal text. It is empty for an item without text.
	Key(it item.Item) string
	// Text returns the text of it; only called when Key(it) is not empty.
	Text(it item.Item) (string, error)
}

// Sync makes the index hold exactly items, like ReplaceDocs, and records
// position, but incrementally: an item whose indexed columns, tags, links
// and text key are as recorded is left alone, an item whose text key is
// unchanged keeps its stored text (texts.Text is not called), and items
// gone from items are removed. On an empty index it is a full rebuild.
func (ix *Index) Sync(items []item.Item, position string, texts Texts) error {
	tx, err := ix.db.Begin()
	if err != nil {
		return fmt.Errorf("index: sync: %w", err)
	}
	defer tx.Rollback()
	type row struct {
		rowid            int64
		key, fingerprint sql.NullString
		seen             bool
	}
	have := map[string]*row{}
	rows, err := tx.Query(`SELECT rowid, id, text_key, fingerprint FROM items`)
	if err != nil {
		return fmt.Errorf("index: sync: %w", err)
	}
	for rows.Next() {
		var id string
		r := &row{}
		if err := rows.Scan(&r.rowid, &id, &r.key, &r.fingerprint); err != nil {
			rows.Close()
			return fmt.Errorf("index: sync: %w", err)
		}
		have[id] = r
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("index: sync: %w", err)
	}
	w, err := newWriter(tx)
	if err != nil {
		return fmt.Errorf("index: sync: %w", err)
	}
	defer w.close()
	for _, it := range items {
		key, fp := texts.Key(it), fingerprint(it)
		r := have[it.ID]
		if r != nil {
			r.seen = true
			if r.key.Valid && r.key.String == key && r.fingerprint.Valid && r.fingerprint.String == fp {
				continue
			}
		}
		keepText := r != nil && r.key.Valid && r.key.String == key
		var text string
		if !keepText && key != "" {
			if text, err = texts.Text(it); err != nil {
				return err
			}
		}
		if r == nil {
			err = w.insert(it, text, key, fp)
		} else {
			err = w.update(r.rowid, it, keepText, text, key, fp)
		}
		if err != nil {
			return fmt.Errorf("index: sync %s: %w", it.ID, err)
		}
	}
	for id, r := range have {
		if !r.seen {
			if err := w.remove(r.rowid, id); err != nil {
				return fmt.Errorf("index: sync: remove %s: %w", id, err)
			}
		}
	}
	if err := setPosition(tx, position); err != nil {
		return fmt.Errorf("index: sync: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("index: sync: %w", err)
	}
	return nil
}

// fingerprint sums what the index stores of it besides its text: when it
// is unchanged, so are the item's row, tags, links and table columns.
func fingerprint(it item.Item) string {
	b, err := json.Marshal(struct {
		Name, ContentType       string
		Size, EventDate, Create int64
		Tags, SystemTags        []string
		DerivedTags             []string
		Links                   []item.Link
		Table                   *item.Table
	}{it.Name, it.ContentType, it.Current().Size, unixSeconds(it.EventDate), unixSeconds(it.Created), it.Tags, it.SystemTags, it.DerivedTags, it.LinksOut, it.Current().Table})
	if err != nil { // plain strings and numbers: cannot happen
		panic(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func setPosition(tx *sql.Tx, position string) error {
	_, err := tx.Exec(`INSERT INTO meta(key, value) VALUES ('position', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, position)
	return err
}

// writer writes items, with their text, tags and links, in a transaction.
// item_text is an external-content table: its entries are added and
// removed by hand, a removal giving the text that was indexed.
type writer struct {
	tx                                        *sql.Tx
	insItem, insTag, insLink, insText, insCol *sql.Stmt
}

func newWriter(tx *sql.Tx) (*writer, error) {
	w := &writer{tx: tx}
	for _, s := range []struct {
		stmt **sql.Stmt
		q    string
	}{
		{&w.insItem, `INSERT INTO items(id, name, content_type, size, event_date, created, text, text_key, fingerprint, rows) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`},
		{&w.insTag, `INSERT OR IGNORE INTO item_tags(tag, item, system) VALUES (?, ?, ?)`},
		{&w.insLink, `INSERT OR IGNORE INTO links(src, dst, type) VALUES (?, ?, ?)`},
		{&w.insText, `INSERT INTO item_text(rowid, text) VALUES (?, ?)`},
		{&w.insCol, `INSERT OR IGNORE INTO item_columns(name, item) VALUES (?, ?)`},
	} {
		stmt, err := tx.Prepare(s.q)
		if err != nil {
			w.close()
			return nil, err
		}
		*s.stmt = stmt
	}
	return w, nil
}

func (w *writer) close() {
	for _, s := range []*sql.Stmt{w.insItem, w.insTag, w.insLink, w.insText, w.insCol} {
		if s != nil {
			s.Close()
		}
	}
}

// nullText is text as the text column holds it: NULL for no text.
func nullText(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// insert adds a new item; key and fp may be nil (unknown).
func (w *writer) insert(it item.Item, text string, key, fp any) error {
	res, err := w.insItem.Exec(it.ID, it.Name, it.ContentType, it.Current().Size, unixSeconds(it.EventDate), unixSeconds(it.Created), nullText(text), key, fp, rowCount(it))
	if err != nil {
		return err
	}
	rowid, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if text != "" {
		if _, err := w.insText.Exec(rowid, text); err != nil {
			return err
		}
	}
	return w.addRelated(rowid, it)
}

// update rewrites an indexed item in place, keeping its stored text when
// keepText, else replacing it with text.
func (w *writer) update(rowid int64, it item.Item, keepText bool, text, key, fp string) error {
	if !keepText {
		if err := w.unindexText(rowid); err != nil {
			return err
		}
		if _, err := w.tx.Exec(`UPDATE items SET text = ? WHERE rowid = ?`, nullText(text), rowid); err != nil {
			return err
		}
		if text != "" {
			if _, err := w.insText.Exec(rowid, text); err != nil {
				return err
			}
		}
	}
	if _, err := w.tx.Exec(`UPDATE items SET name = ?, content_type = ?, size = ?, event_date = ?, created = ?, text_key = ?, fingerprint = ?, rows = ? WHERE rowid = ?`,
		it.Name, it.ContentType, it.Current().Size, unixSeconds(it.EventDate), unixSeconds(it.Created), key, fp, rowCount(it), rowid); err != nil {
		return err
	}
	if err := w.dropRelated(rowid, it.ID); err != nil {
		return err
	}
	return w.addRelated(rowid, it)
}

// remove drops an item, its text, tags, links and table columns.
func (w *writer) remove(rowid int64, id string) error {
	if err := w.unindexText(rowid); err != nil {
		return err
	}
	if err := w.dropRelated(rowid, id); err != nil {
		return err
	}
	_, err := w.tx.Exec(`DELETE FROM items WHERE rowid = ?`, rowid)
	return err
}

// unindexText removes an item's stored text, if any, from item_text.
func (w *writer) unindexText(rowid int64) error {
	_, err := w.tx.Exec(`INSERT INTO item_text(item_text, rowid, text) SELECT 'delete', rowid, text FROM items WHERE rowid = ? AND text IS NOT NULL`, rowid)
	return err
}

// dropRelated removes an item's tags, outgoing links and table columns.
func (w *writer) dropRelated(rowid int64, id string) error {
	for _, q := range []string{`DELETE FROM item_tags WHERE item = ?`, `DELETE FROM item_columns WHERE item = ?`} {
		if _, err := w.tx.Exec(q, rowid); err != nil {
			return err
		}
	}
	_, err := w.tx.Exec(`DELETE FROM links WHERE src = ?`, id)
	return err
}

// addRelated adds an item's tags, outgoing links and table columns.
func (w *writer) addRelated(rowid int64, it item.Item) error {
	for _, list := range []struct {
		tags   []string
		system bool
	}{{it.Tags, false}, {it.DerivedTags, false}, {it.SystemTags, true}} {
		for _, t := range list.tags {
			if _, err := w.insTag.Exec(t, rowid, list.system); err != nil {
				return err
			}
		}
	}
	for _, l := range it.LinksOut {
		if _, err := w.insLink.Exec(l.From, l.To, l.Type); err != nil {
			return err
		}
	}
	if t := parsedTable(it); t != nil {
		for _, c := range t.Columns {
			if _, err := w.insCol.Exec(columnName(c), rowid); err != nil {
				return err
			}
		}
	}
	return nil
}

// parsedTable is the table of it's current version, nil when it has none
// or its content did not parse as CSV.
func parsedTable(it item.Item) *item.Table {
	if t := it.Current().Table; t != nil && t.Error == "" {
		return t
	}
	return nil
}

// rowCount is the items.rows column of it: NULL unless it is a parsed CSV.
func rowCount(it item.Item) any {
	if t := parsedTable(it); t != nil {
		return t.Rows
	}
	return nil
}
