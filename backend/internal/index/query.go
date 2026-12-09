package index

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tanguy/mydata/backend/internal/query"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// Query returns the IDs of the items matching a parsed filter (package
// query), sorted. Terms match as in Find: `tag:<path>` hierarchically,
// other `key:value` terms exactly; a Date matches the item's event date.
// A term it cannot run (an invalid tag, a full-text term) is an error
// wrapping ErrInvalidTerm.
func (ix *Index) Query(e query.Expr) ([]string, error) {
	cond, args, err := condition(e)
	if err != nil {
		return nil, err
	}
	rows, err := ix.db.Query(`SELECT id FROM items WHERE `+cond+` ORDER BY id`, args...)
	if err != nil {
		return nil, fmt.Errorf("index: query: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("index: query: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("index: query: %w", err)
	}
	return ids, nil
}

// condition turns an expression into an SQL condition on items, with its
// arguments.
func condition(e query.Expr) (string, []any, error) {
	switch e := e.(type) {
	case query.And:
		return join(e, " AND ")
	case query.Or:
		return join(e, " OR ")
	case query.Not:
		c, args, err := condition(e.X)
		return "NOT " + c, args, err
	case query.Date:
		return dateCondition(e)
	case query.Term:
		run, ok := termConditions[e.Key]
		if !ok {
			run = tagValueCondition
		}
		return run(e)
	case query.Text:
		return "", nil, fmt.Errorf("%w %q: full-text search is not supported yet; use tag:%s for a tag, or key:value", ErrInvalidTerm, e.Value, e.Value)
	}
	return "", nil, fmt.Errorf("%w: unknown expression %T", ErrInvalidTerm, e)
}

func join[E query.Expr](es []E, op string) (string, []any, error) {
	if len(es) == 0 { // the empty And (Find without terms): everything
		return "1", nil, nil
	}
	conds := make([]string, 0, len(es))
	var args []any
	for _, x := range es {
		c, a, err := condition(x)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, c)
		args = append(args, a...)
	}
	return "(" + strings.Join(conds, op) + ")", args, nil
}

// termConditions runs the terms whose key has its own meaning; any other
// `key:value` term is tagValueCondition. New keys plug in here.
var termConditions = map[string]func(query.Term) (string, []any, error){
	tag.KeyTag:    tagCondition,
	keyLinked:     linkCondition,
	keyLinksTo:    linkCondition,
	keyLinkedFrom: linkCondition,
}

const hasTag = `EXISTS (SELECT 1 FROM item_tags t WHERE t.item = items.rowid AND `

// tagCondition matches `tag:<path>`: a tag equal to path or below it.
func tagCondition(t query.Term) (string, []any, error) {
	p, err := tag.Normalize(t.Value)
	if err != nil {
		return "", nil, fmt.Errorf("%w %s:%s: %v", ErrInvalidTerm, t.Key, t.Value, err)
	}
	return hasTag + `(t.tag = ? OR (t.tag >= ? AND t.tag < ?)))`, []any{p, p + "/", p + "0"}, nil
}

// tagValueCondition matches the exact key:value tag, user or system.
func tagValueCondition(t query.Term) (string, []any, error) {
	v, err := tag.Normalize(t.Key + ":" + t.Value)
	if err != nil {
		return "", nil, fmt.Errorf("%w %s:%s: %v", ErrInvalidTerm, t.Key, t.Value, err)
	}
	return hasTag + `t.tag = ?)`, []any{v}, nil
}

// dateCondition matches event dates in [From, To).
func dateCondition(d query.Date) (string, []any, error) {
	var conds []string
	var args []any
	if !d.From.IsZero() {
		conds = append(conds, `items.event_date >= ?`)
		args = append(args, nanos(d.From))
	}
	if !d.To.IsZero() {
		conds = append(conds, `items.event_date < ?`)
		args = append(args, nanos(d.To))
	}
	if len(conds) == 0 {
		return "1", nil, nil
	}
	return "(" + strings.Join(conds, " AND ") + ")", args, nil
}

// nanos is t in Unix nanoseconds (the event_date column), clamped to the
// range an int64 holds (years 1678 to 2262).
func nanos(t time.Time) int64 {
	switch {
	case t.Before(time.Unix(0, math.MinInt64)):
		return math.MinInt64
	case t.After(time.Unix(0, math.MaxInt64)):
		return math.MaxInt64
	}
	return t.UnixNano()
}
