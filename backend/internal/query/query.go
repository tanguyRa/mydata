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
//   - a bare word is a Text term, a double-quoted string a Text phrase
//     (full-text terms; the index runs them once full-text search exists);
//     `or` is a keyword only as a whole, unquoted word;
//   - `key:value` is a Term (`tag:x` is Term{"tag", "x"}); a value may be
//     double-quoted to hold spaces or parentheses, the quotes are not part
//     of it; values are returned as written (normalising is the index's job);
//   - `@name` is a Saved reference to a saved filter, at the start of a
//     term only (in a value `@` is an ordinary character);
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
	"fmt"
	"strings"
	"time"
)

// Expr is a node of a parsed filter: And, Or, Not, Term, Date, Text or
// Saved.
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

// Text is a full-text term: a bare word, or a quoted phrase (Phrase set)
// whose Value may hold spaces.
type Text struct {
	Value  string
	Phrase bool
}

func (And) expr()  {}
func (Or) expr()   {}
func (Not) expr()  {}
func (Term) expr() {}
func (Date) expr() {}
func (Text) expr() {}

// KeyDate is the key of date terms, parsed into a Date.
const KeyDate = "date"

// Error is a parse error at byte offset Pos of the filter.
type Error struct {
	Pos int
	Msg string
}

func (e *Error) Error() string { return fmt.Sprintf("bad filter at position %d: %s", e.Pos, e.Msg) }

// Parse parses a filter.
func Parse(filter string) (Expr, error) {
	p := &parser{s: filter}
	e, err := p.and()
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.pos < len(p.s) { // only a ')' stops and() before the end
		return nil, p.errorf(p.pos, "unmatched )")
	}
	return e, nil
}

type parser struct {
	s   string
	pos int
}

func (p *parser) errorf(pos int, format string, a ...any) *Error {
	return &Error{Pos: pos, Msg: fmt.Sprintf(format, a...)}
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func (p *parser) skipSpace() {
	for p.pos < len(p.s) && isSpace(p.s[p.pos]) {
		p.pos++
	}
}

// atOr reports whether the next token is the `or` keyword.
func (p *parser) atOr() bool {
	if !strings.HasPrefix(p.s[p.pos:], "or") {
		return false
	}
	end := p.pos + 2
	return end == len(p.s) || isSpace(p.s[end]) || p.s[end] == '(' || p.s[end] == ')'
}

// and parses operands side by side, up to a ')' or the end.
func (p *parser) and() (Expr, error) {
	var out And
	for {
		p.skipSpace()
		if p.pos == len(p.s) || p.s[p.pos] == ')' {
			break
		}
		e, err := p.or()
		if err != nil {
			return nil, err
		}
		if a, ok := e.(And); ok {
			out = append(out, a...)
		} else {
			out = append(out, e)
		}
	}
	switch len(out) {
	case 0:
		return nil, p.errorf(p.pos, "expected a term")
	case 1:
		return out[0], nil
	}
	return out, nil
}

// or parses operands separated by `or`.
func (p *parser) or() (Expr, error) {
	var out Or
	for {
		e, err := p.unary()
		if err != nil {
			return nil, err
		}
		if o, ok := e.(Or); ok {
			out = append(out, o...)
		} else {
			out = append(out, e)
		}
		p.skipSpace()
		if p.pos == len(p.s) || !p.atOr() {
			break
		}
		p.pos += 2
	}
	if len(out) == 1 {
		return out[0], nil
	}
	return out, nil
}

// unary parses a possibly negated term or group.
func (p *parser) unary() (Expr, error) {
	p.skipSpace()
	if p.pos == len(p.s) {
		return nil, p.errorf(p.pos, "expected a term")
	}
	switch c := p.s[p.pos]; {
	case c == '-':
		p.pos++
		if p.pos == len(p.s) || isSpace(p.s[p.pos]) || p.s[p.pos] == ')' {
			return nil, p.errorf(p.pos, "nothing to negate after -")
		}
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return Not{X: x}, nil
	case c == '(':
		p.pos++
		e, err := p.and()
		if err != nil {
			return nil, err
		}
		if p.pos == len(p.s) {
			return nil, p.errorf(p.pos, "missing )")
		}
		p.pos++ // the ')' that stopped and()
		return e, nil
	case c == ')':
		return nil, p.errorf(p.pos, "expected a term before )")
	case p.atOr():
		return nil, p.errorf(p.pos, "or needs a term on each side")
	case c == '@':
		return p.saved()
	}
	return p.term()
}

// term parses `key:value`, a bare word or a quoted phrase.
func (p *parser) term() (Expr, error) {
	start := p.pos
	if p.s[p.pos] == '"' {
		v, err := p.quoted()
		if err != nil {
			return nil, err
		}
		return Text{Value: v, Phrase: true}, nil
	}
	for p.pos < len(p.s) && p.s[p.pos] != ':' && !p.atWordEnd() {
		p.pos++
	}
	if p.pos == len(p.s) || p.s[p.pos] != ':' {
		if p.pos < len(p.s) && (p.s[p.pos] == '(' || p.s[p.pos] == '"') {
			return nil, p.errorf(p.pos, "unexpected %c inside a word (quote it)", p.s[p.pos])
		}
		return Text{Value: p.s[start:p.pos]}, nil
	}
	key := p.s[start:p.pos]
	if key == "" {
		return nil, p.errorf(start, "missing key before :")
	}
	p.pos++ // ':'
	valuePos := p.pos
	var value string
	if p.pos < len(p.s) && p.s[p.pos] == '"' {
		v, err := p.quoted()
		if err != nil {
			return nil, err
		}
		value, valuePos = v, valuePos+1
	} else {
		for p.pos < len(p.s) && !p.atWordEnd() {
			p.pos++
		}
		if p.pos < len(p.s) && (p.s[p.pos] == '(' || p.s[p.pos] == '"') {
			return nil, p.errorf(p.pos, "unexpected %c inside a value (quote the value)", p.s[p.pos])
		}
		value = p.s[valuePos:p.pos]
	}
	if value == "" {
		return nil, p.errorf(valuePos, "missing value after %s:", key)
	}
	if key == KeyDate {
		d, err := parseDate(value)
		if err != nil {
			return nil, p.errorf(valuePos, "%v", err)
		}
		return d, nil
	}
	return Term{Key: key, Value: value}, nil
}

// atWordEnd reports whether an unquoted word or value stops here: at a
// space, a parenthesis or a quote (the last two are errors if not closing
// a group).
func (p *parser) atWordEnd() bool {
	c := p.s[p.pos]
	return isSpace(c) || c == '(' || c == ')' || c == '"'
}

// quoted parses a double-quoted string at p.pos and returns its content.
// It must end the word.
func (p *parser) quoted() (string, error) {
	open := p.pos
	end := strings.IndexByte(p.s[open+1:], '"')
	if end < 0 {
		return "", p.errorf(open, "unterminated quote")
	}
	p.pos = open + 1 + end + 1
	if p.pos < len(p.s) && !isSpace(p.s[p.pos]) && p.s[p.pos] != ')' {
		return "", p.errorf(p.pos, "expected a space after the closing quote")
	}
	return p.s[open+1 : open+1+end], nil
}

// period is a calendar year, month or day, in UTC.
type period struct{ start, end time.Time }

func parsePeriod(s string) (period, error) {
	for _, l := range []struct {
		layout  string
		y, m, d int
		want    string
	}{
		{"2006", 1, 0, 0, "YYYY"},
		{"2006-01", 0, 1, 0, "YYYY-MM"},
		{"2006-01-02", 0, 0, 1, "YYYY-MM-DD"},
	} {
		if len(s) != len(l.layout) {
			continue
		}
		t, err := time.Parse(l.layout, s)
		if err != nil {
			return period{}, fmt.Errorf("invalid date %q (want %s)", s, l.want)
		}
		if t.Year() < 1 { // year 1 starts at the zero time.Time, which means unbounded
			return period{}, fmt.Errorf("invalid date %q (years start at 0001)", s)
		}
		return period{t, t.AddDate(l.y, l.m, l.d)}, nil
	}
	return period{}, fmt.Errorf("invalid date %q (want YYYY, YYYY-MM or YYYY-MM-DD)", s)
}

// parseDate parses a date: value (see the package doc).
func parseDate(v string) (Date, error) {
	for _, op := range []string{">=", "<=", ">", "<"} {
		rest, ok := strings.CutPrefix(v, op)
		if !ok {
			continue
		}
		if rest == "" {
			return Date{}, fmt.Errorf("missing date after %s", op)
		}
		p, err := parsePeriod(rest)
		if err != nil {
			return Date{}, err
		}
		switch op {
		case ">":
			return Date{From: p.end}, nil
		case ">=":
			return Date{From: p.start}, nil
		case "<":
			if p.start.IsZero() {
				return Date{}, fmt.Errorf("no date is before %s", rest)
			}
			return Date{To: p.start}, nil
		default:
			return Date{To: p.end}, nil
		}
	}
	if a, b, ok := strings.Cut(v, ".."); ok {
		if a == "" || b == "" {
			return Date{}, fmt.Errorf("a range needs both bounds (from..to)")
		}
		from, err := parsePeriod(a)
		if err != nil {
			return Date{}, err
		}
		to, err := parsePeriod(b)
		if err != nil {
			return Date{}, err
		}
		if !to.end.After(from.start) {
			return Date{}, fmt.Errorf("range %s ends before it starts", v)
		}
		return Date{From: from.start, To: to.end}, nil
	}
	p, err := parsePeriod(v)
	if err != nil {
		return Date{}, err
	}
	return Date{From: p.start, To: p.end}, nil
}
