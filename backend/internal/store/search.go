package store

import (
	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
)

// Hit is one item found by Search, with a short snippet of its text around
// the match (empty when the query has no full-text term).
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

// Search returns the items matching every term (see package index: tag
// terms, bare words and phrases searched in the items' text), sorted by
// ID, each with a snippet. A term it cannot parse is an error wrapping
// index.ErrInvalidTerm.
func (s *Store) Search(terms []string) ([]Hit, error) {
	// RED stub: tag terms only, no snippet.
	var hits []Hit
	err := s.withIndex(func(ix *index.Index, m *item.Model) error {
		found, err := ix.Search(terms)
		if err != nil {
			return err
		}
		for _, h := range found {
			if it, ok := m.Item(h.ID); ok {
				hits = append(hits, Hit{Item: it, Snippet: h.Snippet})
			}
		}
		return nil
	})
	return hits, err
}

// Reindex drops the index and rebuilds it from the item model and the
// chunk store, whatever position it records. The index is never the
// source of truth: results are the same before and after.
func (s *Store) Reindex() (ReindexStats, error) {
	// RED stub: does nothing.
	return ReindexStats{}, nil
}
