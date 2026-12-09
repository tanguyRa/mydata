// Package query is the Query module (PRD): it parses the filter language
// into an expression tree that the index runs. The grammar is written up in
// docs/filter-language.md.
//
// Shape of the tree Parse returns (canonical, so trees compare with ==/
// reflect.DeepEqual):
//   - a single term is returned as itself, not wrapped;
//   - terms side by side are an And, flattened (`a b c` is And{a, b, c});
//   - `or` between terms is an Or, flattened; `or` binds tighter than the
//     implicit AND, as in Gmail: `a b or c` is And{a, Or{b, c}};
//   - `-x` is Not{x}, for a term or a parenthesised group;
//   - parentheses only group: `(a)` is a;
//   - `key:value` is a Term (`tag:x` is Term{"tag", "x"}); a value may be
//     double-quoted to hold spaces or parentheses, the quotes are not part
//     of it; values are returned as written (normalising is the index's job);
//   - `date:` is a Date: a half-open UTC interval [From, To), a zero bound
//     being unbounded. A period (`2024`, `2024-03`, `2024-03-15`) covers
//     itself; `>p` starts after p, `>=p` at p, `<p` ends before p, `<=p`
//     after p; `p..q` runs from the start of p to the end of q (inclusive
//     bounds).
//
// Errors are *Error, with Pos the 0-based byte offset in the filter where
// parsing failed.
package query

import (
	"errors"
	"fmt"
	"time"
)

// Expr is a node of a parsed filter: And, Or, Not, Term or Date.
type Expr interface{ expr() }

// And matches items matching every operand.
type And []Expr

// Or matches items matching at least one operand.
type Or []Expr

// Not matches items not matching X.
type Not struct{ X Expr }

// Term is a `key:value` term (`tag:work`, `type:pdf`, `client:acme`).
type Term struct {
	Key   string
	Value string
}

// Date matches items whose event date is in [From, To); a zero bound is
// unbounded.
type Date struct {
	From, To time.Time
}

func (And) expr()  {}
func (Or) expr()   {}
func (Not) expr()  {}
func (Term) expr() {}
func (Date) expr() {}

// Error is a parse error at byte offset Pos of the filter.
type Error struct {
	Pos int
	Msg string
}

func (e *Error) Error() string { return fmt.Sprintf("bad filter at position %d: %s", e.Pos, e.Msg) }

// Parse parses a filter.
func Parse(filter string) (Expr, error) {
	return nil, errors.New("query: not implemented") // TODO(M1-05)
}
