package store

import (
	"time"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
	"github.com/tanguy/mydata/backend/internal/query"
)

// SetDate overrides the event date of item id with d and returns the item,
// or an error wrapping ErrNotFound.
func (s *Store) SetDate(id string, d time.Time) (item.Item, error) {
	return s.appendItemOp(id, func() (oplog.Op, error) { return item.SetDateOp(id, d) })
}

// ClearDate drops the event date override of item id (a no-op without
// one) and returns the item, or an error wrapping ErrNotFound.
func (s *Store) ClearDate(id string) (item.Item, error) {
	return s.appendItemOp(id, func() (oplog.Op, error) { return item.ClearDateOp(id) })
}

// appendItemOp checks item id exists, appends the operation newOp returns
// and returns the item.
func (s *Store) appendItemOp(id string, newOp func() (oplog.Op, error)) (item.Item, error) {
	if _, err := s.Item(id); err != nil {
		return item.Item{}, err
	}
	op, err := newOp()
	if err != nil {
		return item.Item{}, err
	}
	if _, err := s.log.Append(op); err != nil {
		return item.Item{}, err
	}
	return s.Item(id)
}

// Query returns the items matching filter, in the filter language (package
// query), sorted by ID. A filter that does not parse is a *query.Error; a
// term the index cannot run is an error wrapping index.ErrInvalidTerm; a
// `@name` naming no saved filter wraps ErrFilterNotFound.
func (s *Store) Query(filter string) ([]item.Item, error) {
	e, err := query.Parse(filter)
	if err != nil {
		return nil, err
	}
	if e, err = s.resolveSaved(e); err != nil {
		return nil, err
	}
	var items []item.Item
	err = s.withIndex(func(ix *index.Index, m *item.Model) error {
		ids, err := ix.Query(e)
		if err != nil {
			return err
		}
		items = make([]item.Item, 0, len(ids))
		for _, id := range ids {
			if it, ok := m.Item(id); ok {
				items = append(items, it)
			}
		}
		return nil
	})
	return items, err
}
