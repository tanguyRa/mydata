package item

import (
	"errors"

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

type linkBody struct {
	To   string `json:"to"`
	Type string `json:"type"`
}
