package index

import (
	"fmt"
	"strings"

	"github.com/tanguy/mydata/backend/internal/item"
)

// Link terms (links-to:, linked-from:, linked:) are parsed into a linkTerm,
// then turned into SQL on the links table; the two steps are separate so a
// query parser can hold the parsed term as a node and ask for its SQL.

// Link term keys.
const (
	keyLinked     = "linked"
	keyLinksTo    = "links-to"
	keyLinkedFrom = "linked-from"
)

// linkTerm is a parsed link term: items linked to or from ID, in the
// direction its key names, optionally only by links of Type.
type linkTerm struct {
	Key  string // keyLinked, keyLinksTo or keyLinkedFrom
	ID   string
	Type string // "" for any type
}

// parseLinkTerm parses `<key>:<id>[/<type>]`; ok is false when term is not
// a link term. The type is normalised like a link type (item package); the
// ID is matched exactly (IDs hold no `/`).
func parseLinkTerm(term string) (lt linkTerm, ok bool, err error) {
	key, value, _ := strings.Cut(strings.TrimSpace(term), ":")
	switch key {
	case keyLinked, keyLinksTo, keyLinkedFrom:
	default:
		return linkTerm{}, false, nil
	}
	id, typ, typed := strings.Cut(value, "/")
	if id == "" {
		return linkTerm{}, true, fmt.Errorf("%w %q: %s: needs an item ID", ErrInvalidTerm, term, key)
	}
	if typed {
		if typ, err = item.NormalizeLinkType(typ); err != nil {
			return linkTerm{}, true, fmt.Errorf("%w %q: %v", ErrInvalidTerm, term, err)
		}
	}
	return linkTerm{Key: key, ID: id, Type: typ}, true, nil
}

// sql is the term as an SQL condition on items, with its arguments.
func (lt linkTerm) sql() (string, []any) {
	var args []any
	// One direction: this item is `self` and `other` is the term's ID.
	dir := func(self, other string) string {
		c := `EXISTS (SELECT 1 FROM links l WHERE l.` + self + ` = items.id AND l.` + other + ` = ?`
		args = append(args, lt.ID)
		if lt.Type != "" {
			c += ` AND l.type = ?`
			args = append(args, lt.Type)
		}
		return c + `)`
	}
	switch lt.Key {
	case keyLinksTo:
		return dir("src", "dst"), args
	case keyLinkedFrom:
		return dir("dst", "src"), args
	default:
		return `(` + dir("src", "dst") + ` OR ` + dir("dst", "src") + `)`, args
	}
}
