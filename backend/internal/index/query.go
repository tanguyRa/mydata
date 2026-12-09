package index

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tanguy/mydata/backend/internal/query"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// Query returns the IDs of the items matching a parsed filter (package
// query), sorted: the IDs of Search's hits.
func (ix *Index) Query(e query.Expr) ([]string, error) {
	hits, err := ix.Search(e)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	return ids, nil
}

// Hit is one item found by Search, with a short snippet of its text around
// the match of the full-text terms; Snippet is empty when the filter has
// no full-text term outside a negation, or when the item matched without
// one (through an `or`).
type Hit struct {
	ID      string
	Snippet string
}

// snippetTokens is how many tokens a snippet holds, about a short line.
const snippetTokens = 12

// maxSnippet caps a snippet's length in bytes, for very long tokens.
const maxSnippet = 200

// Search returns the items matching a parsed filter (package query),
// sorted by ID, each with a snippet. Terms match as in Find:
// `tag:<path>` hierarchically, other `key:value` terms exactly; a Date
// matches the item's event date; a Text term matches the item's text. A
// term it cannot run (an invalid tag or link term) is an error wrapping
// ErrInvalidTerm.
func (ix *Index) Search(e query.Expr) ([]Hit, error) {
	cond, args, err := condition(e)
	if err != nil {
		return nil, err
	}
	snippet := `''`
	if m := snippetMatch(e); m != "" {
		snippet = fmt.Sprintf(`coalesce((SELECT snippet(item_text, 0, '', '', '…', %d) FROM item_text WHERE item_text MATCH ? AND item_text.rowid = items.rowid), '')`, snippetTokens)
		args = append([]any{m}, args...)
	}
	rows, err := ix.db.Query(`SELECT id, `+snippet+` FROM items WHERE `+cond+` ORDER BY id`, args...)
	if err != nil {
		return nil, fmt.Errorf("index: query: %w", err)
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.ID, &h.Snippet); err != nil {
			return nil, fmt.Errorf("index: query: %w", err)
		}
		h.Snippet = oneLine(h.Snippet)
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("index: query: %w", err)
	}
	return hits, nil
}

// snippetMatch is the full-text query a snippet shows: any of the Text
// terms of e outside a negation; empty when there is none.
func snippetMatch(e query.Expr) string {
	var phrases []string
	var walk func(query.Expr)
	walk = func(e query.Expr) {
		switch e := e.(type) {
		case query.And:
			for _, x := range e {
				walk(x)
			}
		case query.Or:
			for _, x := range e {
				walk(x)
			}
		case query.Text:
			phrases = append(phrases, ftsPhrase(e.Value))
		}
	}
	walk(e)
	return strings.Join(phrases, " OR ")
}

// ftsPhrase quotes a user's word or phrase as one FTS5 string, so it is
// taken literally: the tokenizer splits it into words matched adjacent and
// in order, and nothing in it is an operator. Inner quotes are doubled.
func ftsPhrase(v string) string {
	return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
}

// oneLine collapses the whitespace of a snippet into single spaces and caps
// its length, on a rune boundary.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= maxSnippet {
		return s
	}
	cut := maxSnippet
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// textCondition matches the items whose text holds a word or phrase; an
// empty one is invalid.
func textCondition(t query.Text) (string, []any, error) {
	if strings.TrimSpace(t.Value) == "" {
		return "", nil, fmt.Errorf("%w: empty phrase", ErrInvalidTerm)
	}
	return `items.rowid IN (SELECT rowid FROM item_text WHERE item_text MATCH ?)`, []any{ftsPhrase(t.Value)}, nil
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
		return textCondition(e)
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
	keyColumn:     columnCondition,
	keyRows:       rowsCondition,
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
		args = append(args, unixSeconds(d.From))
	}
	if !d.To.IsZero() {
		conds = append(conds, `items.event_date < ?`)
		args = append(args, unixSeconds(d.To))
	}
	if len(conds) == 0 {
		return "1", nil, nil
	}
	return "(" + strings.Join(conds, " AND ") + ")", args, nil
}

// unixSeconds is t in whole Unix seconds, rounded down (the date
// columns). Bounds are whole seconds, so rounding down keeps
// [From, To) exact, and seconds cover any year a time.Time holds.
func unixSeconds(t time.Time) int64 { return t.Unix() }
