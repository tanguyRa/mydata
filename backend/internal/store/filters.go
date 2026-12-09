package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/tanguy/mydata/backend/internal/oplog"
	"github.com/tanguy/mydata/backend/internal/query"
)

// Saved filters are replicated metadata, like items: they live in the
// operation log, not in a side file, so they sync with it (M3).
//
// Operation kinds (Op.Item is empty; the body names the filter):
//   - filter.save: body {name, filter}, saves or replaces a filter;
//   - filter.remove: body {name}, deletes it.
//
// Replayed in HLC order, the latest operation on a name wins (last writer
// wins). The item model skips these kinds.
const (
	KindFilterSave   = "filter.save"
	KindFilterRemove = "filter.remove"
)

var (
	// ErrFilterNotFound is returned for a saved filter name the store does
	// not hold (filter rm, or a `@name` term).
	ErrFilterNotFound = errors.New("no such saved filter")
	// ErrInvalidFilterName is returned by SaveFilter for a malformed name.
	ErrInvalidFilterName = errors.New("invalid saved filter name")
	// ErrFilterCycle is returned for saved filters that refer to themselves,
	// directly or through other saved filters.
	ErrFilterCycle = errors.New("saved filter refers to itself")
)

// SavedFilter is a named filter, run with `find @<name>`.
type SavedFilter struct {
	Name   string `json:"name"`
	Filter string `json:"filter"`
}

// SaveFilter saves filter under name, replacing any filter of that name.
// The filter must parse (a *query.Error otherwise), may only refer to
// saved filters that exist (ErrFilterNotFound) and must not refer to
// itself, directly or through other saved filters (ErrFilterCycle). name
// must satisfy query.ValidName (ErrInvalidFilterName).
func (s *Store) SaveFilter(name, filter string) (SavedFilter, error) {
	if !query.ValidName(name) {
		return SavedFilter{}, fmt.Errorf("%w %q: use letters, digits, -, _ and . only", ErrInvalidFilterName, name)
	}
	e, err := query.Parse(filter)
	if err != nil {
		return SavedFilter{}, err
	}
	filters, err := s.savedFilters()
	if err != nil {
		return SavedFilter{}, err
	}
	filters[name] = filter
	if _, err := resolve(e, filters, []string{name}); err != nil {
		return SavedFilter{}, err
	}
	f := SavedFilter{Name: name, Filter: filter}
	return f, s.appendFilterOp(KindFilterSave, f)
}

// Filters lists the saved filters, sorted by name.
func (s *Store) Filters() ([]SavedFilter, error) {
	filters, err := s.savedFilters()
	if err != nil {
		return nil, err
	}
	out := make([]SavedFilter, 0, len(filters))
	for name, f := range filters {
		out = append(out, SavedFilter{Name: name, Filter: f})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// RemoveFilter deletes the saved filter name and returns it, or an error
// wrapping ErrFilterNotFound. Filters referring to it are kept; running
// them fails with ErrFilterNotFound until it is saved again.
func (s *Store) RemoveFilter(name string) (SavedFilter, error) {
	filters, err := s.savedFilters()
	if err != nil {
		return SavedFilter{}, err
	}
	f, ok := filters[name]
	if !ok {
		return SavedFilter{}, fmt.Errorf("%w: %s", ErrFilterNotFound, name)
	}
	return SavedFilter{Name: name, Filter: f}, s.appendFilterOp(KindFilterRemove, SavedFilter{Name: name})
}

type filterBody struct {
	Name   string `json:"name"`
	Filter string `json:"filter,omitempty"`
}

func (s *Store) appendFilterOp(kind string, f SavedFilter) error {
	b, err := json.Marshal(filterBody(f))
	if err != nil {
		return err
	}
	_, err = s.log.Append(oplog.Op{Kind: kind, Body: b})
	return err
}

// savedFilters replays the filter operations of the log: name → filter.
func (s *Store) savedFilters() (map[string]string, error) {
	ops, err := s.log.Ops() // in HLC order
	if err != nil {
		return nil, err
	}
	filters := map[string]string{}
	for _, op := range ops {
		if op.Kind != KindFilterSave && op.Kind != KindFilterRemove {
			continue
		}
		var b filterBody
		if err := json.Unmarshal(op.Body, &b); err != nil {
			return nil, fmt.Errorf("store: decode %s: %w", op.Kind, err)
		}
		if op.Kind == KindFilterSave {
			filters[b.Name] = b.Filter
		} else {
			delete(filters, b.Name)
		}
	}
	return filters, nil
}

// resolveSaved replaces the saved filter references of e by the filters
// they name (resolve).
func (s *Store) resolveSaved(e query.Expr) (query.Expr, error) {
	filters, err := s.savedFilters()
	if err != nil {
		return nil, err
	}
	return resolve(e, filters, nil)
}

// resolve replaces the saved filter references in e by the expressions
// of the filters they name, recursively. via holds the names being
// resolved, to detect cycles (which replication could create even though
// SaveFilter refuses them).
func resolve(e query.Expr, filters map[string]string, via []string) (query.Expr, error) {
	switch e := e.(type) {
	case query.Saved:
		for _, n := range via {
			if n == e.Name {
				return nil, fmt.Errorf("%w: @%s", ErrFilterCycle, e.Name)
			}
		}
		f, ok := filters[e.Name]
		if !ok {
			return nil, fmt.Errorf("%w: @%s", ErrFilterNotFound, e.Name)
		}
		x, err := query.Parse(f)
		if err != nil {
			return nil, fmt.Errorf("saved filter @%s does not parse: %v", e.Name, err)
		}
		return resolve(x, filters, append(via[:len(via):len(via)], e.Name))
	case query.And:
		return resolveList(e, filters, via)
	case query.Or:
		out, err := resolveList(e, filters, via)
		return query.Or(out), err
	case query.Not:
		x, err := resolve(e.X, filters, via)
		return query.Not{X: x}, err
	}
	return e, nil
}

func resolveList[E ~[]query.Expr](es E, filters map[string]string, via []string) (query.And, error) {
	out := make(query.And, len(es))
	for i, x := range es {
		r, err := resolve(x, filters, via)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return out, nil
}
