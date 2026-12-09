// Package index is the index (CONTEXT.md): a local, derived projection of
// the item model in SQLite, used by find and tags. It is never replicated
// and always rebuildable from the item model.
//
// Find terms (ANDed):
//   - tag:<path>   matches a tag equal to <path> or below it (`tag:work`
//     matches `work` and `work/clientA`, not `workshop`)
//   - <key>:<value> matches that exact key:value tag, user or system
//     (`client:acme`, `type:markdown`, `ext:pdf`)
//
// TODO(M1-04): stub written in the RED phase.
package index

import (
	"errors"

	"github.com/tanguy/mydata/backend/internal/item"
)

// ErrInvalidTerm is returned by Find for a term it cannot parse.
var ErrInvalidTerm = errors.New("invalid find term")

// TagCount is one tag and the number of items carrying it.
type TagCount struct {
	Tag    string
	Count  int
	System bool // a system tag
}

// Index is an opened index.
type Index struct{}

// Open opens the index stored in dir, creating dir and an empty index if
// needed.
func Open(dir string) (*Index, error) {
	return &Index{}, nil
}

// Close releases the index.
func (ix *Index) Close() error { return nil }

// Replace makes the index hold exactly items, dropping anything else.
func (ix *Index) Replace(items []item.Item) error { return nil }

// Find returns the IDs of the items matching every term, sorted.
func (ix *Index) Find(terms []string) ([]string, error) { return nil, nil }

// Tags lists every tag carried by at least one item, with its item count,
// sorted by tag.
func (ix *Index) Tags() ([]TagCount, error) { return nil, nil }
