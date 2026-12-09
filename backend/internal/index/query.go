package index

import (
	"errors"

	"github.com/tanguy/mydata/backend/internal/query"
)

// Query returns the IDs of the items matching a parsed filter (package
// query), sorted. Terms match as in Find: `tag:<path>` hierarchically,
// other `key:value` terms exactly; a Date matches the item's event date.
// A term it cannot run (an invalid tag) is an error wrapping ErrInvalidTerm.
func (ix *Index) Query(e query.Expr) ([]string, error) {
	return nil, errors.New("index: Query not implemented") // TODO(M1-05)
}
