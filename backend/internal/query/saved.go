package query

import "unicode"

// Saved is a reference to a saved filter, written `@<name>` (`@invoices`).
// The parser only names it; the store resolves it to the saved filter's
// expression. `@` starts a reference only at the start of a term: inside a
// value it is an ordinary character (`from:alice@x.com`).
type Saved struct {
	Name string
}

func (Saved) expr() {}

// ValidName reports whether name can name a saved filter: one or more
// letters, digits, `-`, `_` or `.`, so that `@<name>` is always a single
// term.
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' && r != '.' {
			return false
		}
	}
	return true
}

// saved parses `@<name>` at p.pos.
func (p *parser) saved() (Expr, error) {
	p.pos++ // '@'
	start := p.pos
	for p.pos < len(p.s) && !p.atWordEnd() {
		p.pos++
	}
	name := p.s[start:p.pos]
	if name == "" {
		return nil, p.errorf(start, "missing saved filter name after @")
	}
	if !ValidName(name) {
		return nil, p.errorf(start, "invalid saved filter name %q (letters, digits, -, _ and . only)", name)
	}
	if p.pos < len(p.s) && (p.s[p.pos] == '(' || p.s[p.pos] == '"') {
		return nil, p.errorf(p.pos, "unexpected %c after a saved filter name", p.s[p.pos])
	}
	return Saved{Name: name}, nil
}
