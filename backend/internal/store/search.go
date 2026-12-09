package store

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tanguy/mydata/backend/internal/extract"
	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/query"
)

// Hit is one item found by Search, with a short snippet of its text around
// the match (empty when the filter has no full-text term).
type Hit struct {
	Item    item.Item
	Snippet string
}

// ReindexStats reports what Reindex put in the index.
type ReindexStats struct {
	// Items is the number of items indexed.
	Items int
	// TextIndexed is how many of them had their text indexed (package
	// extract: text types up to its size cap).
	TextIndexed int
}

// Search returns the items matching filter, in the filter language
// (package query: tag, key:value and date terms, bare words and quoted
// phrases searched in the items' text), sorted by ID, each with a snippet.
// A filter that does not parse is a *query.Error; a term the index cannot
// run is an error wrapping index.ErrInvalidTerm.
func (s *Store) Search(filter string) ([]Hit, error) {
	e, err := query.Parse(filter)
	if err != nil {
		return nil, err
	}
	var hits []Hit
	err = s.withIndex(func(ix *index.Index, m *item.Model) error {
		found, err := ix.Search(e)
		if err != nil {
			return err
		}
		hits = make([]Hit, 0, len(found))
		for _, h := range found {
			if it, ok := m.Item(h.ID); ok {
				hits = append(hits, Hit{Item: it, Snippet: h.Snippet})
			}
		}
		return nil
	})
	return hits, err
}

// Query is Search without the snippets.
func (s *Store) Query(filter string) ([]item.Item, error) {
	hits, err := s.Search(filter)
	if err != nil {
		return nil, err
	}
	items := make([]item.Item, len(hits))
	for i, h := range hits {
		items[i] = h.Item
	}
	return items, nil
}

// Reindex drops the index and rebuilds it from the item model and the
// chunk store, whatever position it records. The index is never the
// source of truth: results are the same before and after.
func (s *Store) Reindex() (ReindexStats, error) {
	if err := os.RemoveAll(filepath.Join(s.dir, indexDir)); err != nil {
		return ReindexStats{}, fmt.Errorf("store: drop index: %w", err)
	}
	var stats ReindexStats
	err := s.withIndex(func(_ *index.Index, m *item.Model) error {
		items := m.Items()
		stats.Items = len(items)
		for _, it := range items {
			if hasText(it) {
				stats.TextIndexed++
			}
		}
		return nil
	})
	return stats, err
}

// hasText reports whether the index holds the text of it's current
// version: its content type has an extractor and it is within the cap.
func hasText(it item.Item) bool {
	return extract.Has(it.ContentType, it.Current().Size)
}

// docs reads the text of every item that has one, for the index.
func (s *Store) docs(items []item.Item) ([]index.Doc, error) {
	docs := make([]index.Doc, len(items))
	var buf bytes.Buffer
	for i, it := range items {
		docs[i].Item = it
		if !hasText(it) {
			continue
		}
		buf.Reset()
		if err := s.chunks.Get(it.Current().Chunks, &buf); err != nil {
			return nil, fmt.Errorf("store: read %s for the index: %w", it.ID, err)
		}
		docs[i].Text, _ = extract.Text(it.ContentType, buf.Bytes())
	}
	return docs, nil
}
