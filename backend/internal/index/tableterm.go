package index

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tanguy/mydata/backend/internal/query"
)

// Table terms match CSVs by their table (item.Table): column:<name> and
// rows:[op]N.
const (
	keyColumn = "column"
	keyRows   = "rows"
)

// columnName is a column name as item_columns holds it and column: terms
// match it: lowercased, surrounding spaces trimmed.
func columnName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// columnCondition matches `column:<name>`: CSVs with a column of that name.
func columnCondition(t query.Term) (string, []any, error) {
	name := columnName(t.Value)
	if name == "" {
		return "", nil, fmt.Errorf("%w %s:%s: needs a column name", ErrInvalidTerm, t.Key, t.Value)
	}
	return `EXISTS (SELECT 1 FROM item_columns c WHERE c.item = items.rowid AND c.name = ?)`, []any{name}, nil
}

// rowsCondition matches `rows:[op]N`: CSVs whose row count compares to N.
// An item without a row count (NULL: not a parsed CSV) never matches it,
// so a negated rows: term takes such items in.
func rowsCondition(t query.Term) (string, []any, error) {
	op, n := "=", t.Value
	for _, o := range []string{">=", "<=", ">", "<"} {
		if rest, ok := strings.CutPrefix(n, o); ok {
			op, n = o, rest
			break
		}
	}
	count, err := strconv.ParseUint(n, 10, 63)
	if err != nil { // digits only: ParseUint takes no sign
		return "", nil, fmt.Errorf("%w %s:%s: want a row count, optionally after > >= < or <=", ErrInvalidTerm, t.Key, t.Value)
	}
	return `(items.rows IS NOT NULL AND items.rows ` + op + ` ?)`, []any{int64(count)}, nil
}
