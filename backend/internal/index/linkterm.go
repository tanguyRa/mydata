package index

import (
	"fmt"
	"strings"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/query"
)

// Link terms (links-to:, linked-from:, linked:) are parsed into a linkTerm,
// then turned into SQL on the links table; the two steps are separate so a
// query term (package query) reaches them through termConditions.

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

// parseLinkTerm parses a `<key>:<id>[/<type>]` term whose key is a link
// key. The type is normalised like a link type (item package); the ID is
// matched exactly (IDs hold no `/`).
func parseLinkTerm(t query.Term) (linkTerm, error) {
	id, typ, typed := strings.Cut(t.Value, "/")
	if id == "" {
		return linkTerm{}, fmt.Errorf("%w %s:%s: %s: needs an item ID", ErrInvalidTerm, t.Key, t.Value, t.Key)
	}
	if typed {
		var err error
		if typ, err = item.NormalizeLinkType(typ); err != nil {
			return linkTerm{}, fmt.Errorf("%w %s:%s: %v", ErrInvalidTerm, t.Key, t.Value, err)
		}
	}
	return linkTerm{Key: t.Key, ID: id, Type: typ}, nil
}

// linkCondition is the termConditions entry of the link keys.
func linkCondition(t query.Term) (string, []any, error) {
	lt, err := parseLinkTerm(t)
	if err != nil {
		return "", nil, err
	}
	c, args := lt.sql()
	return c, args, nil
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
