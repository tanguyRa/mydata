package store

import (
	"fmt"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
)

// Link adds the link from -> to of type typ and returns it. Both items
// must exist (an error wrapping ErrNotFound otherwise); typ is trimmed and
// must be a valid link type (an error wrapping item.ErrInvalidLinkType
// otherwise). Linking twice is a no-op: links are an add/remove set.
func (s *Store) Link(from, to, typ string) (item.Link, error) {
	return s.changeLink(from, to, typ, item.LinkOp)
}

// Unlink removes the link from -> to of type typ. Both items must exist
// (an error wrapping ErrNotFound otherwise); removing a link that does not
// exist is a no-op.
func (s *Store) Unlink(from, to, typ string) error {
	_, err := s.changeLink(from, to, typ, item.UnlinkOp)
	return err
}

func (s *Store) changeLink(from, to, typ string, newOp func(from, to, typ string) (oplog.Op, error)) (item.Link, error) {
	typ, err := item.NormalizeLinkType(typ)
	if err != nil {
		return item.Link{}, err
	}
	m, err := s.model()
	if err != nil {
		return item.Link{}, err
	}
	for _, id := range []string{from, to} {
		if _, ok := m.Item(id); !ok {
			return item.Link{}, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
	}
	op, err := newOp(from, to, typ)
	if err != nil {
		return item.Link{}, err
	}
	if _, err := s.log.Append(op); err != nil {
		return item.Link{}, err
	}
	return item.Link{From: from, To: to, Type: typ}, nil
}

// Names returns the display names of the given items; IDs the store does
// not hold are left out.
func (s *Store) Names(ids []string) (map[string]string, error) {
	m, err := s.model()
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(ids))
	for _, id := range ids {
		if it, ok := m.Item(id); ok {
			names[id] = it.Name
		}
	}
	return names, nil
}
