package store

import "github.com/tanguy/mydata/backend/internal/item"

// Link adds the link from -> to of type typ and returns it. Both items
// must exist (an error wrapping ErrNotFound otherwise); typ is trimmed and
// must be a valid link type (an error wrapping item.ErrInvalidLinkType
// otherwise). Linking twice is a no-op: links are an add/remove set.
func (s *Store) Link(from, to, typ string) (item.Link, error) {
	return item.Link{}, nil // TODO(M1-10)
}

// Unlink removes the link from -> to of type typ. Both items must exist
// (an error wrapping ErrNotFound otherwise); removing a link that does not
// exist is a no-op.
func (s *Store) Unlink(from, to, typ string) error {
	return nil // TODO(M1-10)
}
