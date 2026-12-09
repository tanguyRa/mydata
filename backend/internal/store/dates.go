package store

import (
	"errors"
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
)

// SetDate overrides the event date of item id with d and returns the item,
// or an error wrapping ErrNotFound.
func (s *Store) SetDate(id string, d time.Time) (item.Item, error) {
	return item.Item{}, errors.New("store: SetDate not implemented") // TODO(M1-05)
}

// ClearDate drops the event date override of item id (a no-op without
// one) and returns the item, or an error wrapping ErrNotFound.
func (s *Store) ClearDate(id string) (item.Item, error) {
	return item.Item{}, errors.New("store: ClearDate not implemented") // TODO(M1-05)
}

// Query returns the items matching filter, in the filter language (package
// query), sorted by ID. A filter that does not parse is a *query.Error; a
// term the index cannot run is an error wrapping index.ErrInvalidTerm.
func (s *Store) Query(filter string) ([]item.Item, error) {
	return nil, errors.New("store: Query not implemented") // TODO(M1-05)
}
