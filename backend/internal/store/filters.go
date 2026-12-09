package store

import "errors"

// TODO(M1-06): saved filters. Stubs from the RED phase; see filters_test.go.

var (
	// ErrFilterNotFound is returned for a saved filter name the store does
	// not hold (filter rm, or a `@name` term).
	ErrFilterNotFound = errors.New("no such saved filter")
	// ErrInvalidFilterName is returned by SaveFilter for a malformed name.
	ErrInvalidFilterName = errors.New("invalid saved filter name")
)

// SavedFilter is a named filter, run with `find @<name>`.
type SavedFilter struct {
	Name   string `json:"name"`
	Filter string `json:"filter"`
}

// SaveFilter saves filter under name, replacing any filter of that name.
// The filter must parse (a *query.Error otherwise) and must not refer to
// itself, directly or through other saved filters.
func (s *Store) SaveFilter(name, filter string) (SavedFilter, error) {
	return SavedFilter{}, errors.New("SaveFilter: not implemented")
}

// Filters lists the saved filters, sorted by name.
func (s *Store) Filters() ([]SavedFilter, error) {
	return nil, errors.New("Filters: not implemented")
}

// RemoveFilter deletes the saved filter name and returns it, or an error
// wrapping ErrFilterNotFound.
func (s *Store) RemoveFilter(name string) (SavedFilter, error) {
	return SavedFilter{}, errors.New("RemoveFilter: not implemented")
}
