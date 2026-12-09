package item

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/tanguy/mydata/backend/internal/oplog"
)

// Link operation kinds. A link op is filed under its source item (Op.Item
// is the link's From); its body names the target and the type.
const (
	KindLink   = "item.link"
	KindUnlink = "item.unlink"
)

// Reserved link types: free-form types are allowed, these have a meaning
// mydata itself relies on (connectors, extractors).
const (
	LinkReferences   = "references"
	LinkReplyTo      = "reply-to"
	LinkAttachmentOf = "attachment-of"
	LinkWikilink     = "wikilink"
)

// ErrInvalidLinkType is returned for a link type that is empty or holds
// whitespace or control characters.
var ErrInvalidLinkType = errors.New("invalid link type")

// Link is a typed, directed relation between two items (CONTEXT.md).
type Link struct {
	From string
	To   string
	Type string
}

// LinkOp returns the operation linking item from to item to with type typ.
func LinkOp(from, to, typ string) (oplog.Op, error) {
	return newOp(KindLink, from, linkBody{To: to, Type: typ})
}

// UnlinkOp returns the operation removing the link from -> to of type typ.
func UnlinkOp(from, to, typ string) (oplog.Op, error) {
	return newOp(KindUnlink, from, linkBody{To: to, Type: typ})
}

// NormalizeLinkType trims typ and checks it is a valid link type: not
// empty, without whitespace or control characters. Otherwise it returns an
// error wrapping ErrInvalidLinkType.
func NormalizeLinkType(typ string) (string, error) {
	t := strings.TrimSpace(typ)
	if t == "" {
		return "", fmt.Errorf("%w: the type must not be empty", ErrInvalidLinkType)
	}
	if strings.IndexFunc(t, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", fmt.Errorf("%w %q: no whitespace or control characters", ErrInvalidLinkType, t)
	}
	return t, nil
}

// applyLink applies an item.link or item.unlink to the model's link set:
// an add/remove set keyed by (from, to, type), replayed in HLC order.
// Whether both ends exist is decided once the whole log is replayed
// (attachLinks), not at the op's HLC: with replication a link can reach a
// device before, or sort before, the create of one of its items.
func (m *Model) applyLink(op oplog.Op) error {
	var b linkBody
	if err := json.Unmarshal(op.Body, &b); err != nil {
		return fmt.Errorf("item: decode %s of %s: %w", op.Kind, op.Item, err)
	}
	l := Link{From: op.Item, To: b.To, Type: b.Type}
	if op.Kind == KindLink {
		m.links[l] = true
	} else {
		delete(m.links, l)
	}
	return nil
}

// attachLinks files every link of the replayed set under its source and
// target items; links whose source or target does not exist are ignored.
func (m *Model) attachLinks() {
	for l := range m.links {
		from, ok := m.items[l.From]
		if !ok {
			continue
		}
		to, ok := m.items[l.To]
		if !ok {
			continue
		}
		from.out[l] = true
		to.in[l] = true
	}
}

// sortedLinks lists a link set sorted by type, then by the other item's ID
// (To for outgoing links, From for incoming ones).
func sortedLinks(set map[Link]bool, outgoing bool) []Link {
	out := make([]Link, 0, len(set))
	for l := range set {
		out = append(out, l)
	}
	other := func(l Link) string {
		if outgoing {
			return l.To
		}
		return l.From
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return other(out[i]) < other(out[j])
	})
	return out
}

type linkBody struct {
	To   string `json:"to"`
	Type string `json:"type"`
}
