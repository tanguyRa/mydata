package store

import (
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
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
