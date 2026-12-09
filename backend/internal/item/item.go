// Package item is the item model: items, their versions and names, as a
// projection of the operation log (PRD working assumption 3). Nothing here
// is stored; Rebuild derives the model from the log's operations.
//
// Operation kinds defined here (the log's Op.Kind):
//   - item.create: a new item with its first version
//   - item.rename: a new display name (last writer, by HLC, wins)
package item

import (
	"errors"
	"time"

	"github.com/tanguy/mydata/backend/internal/chunk"
	"github.com/tanguy/mydata/backend/internal/oplog"
)

var errNotImplemented = errors.New("item: not implemented")

// Version is one immutable state of an item's content.
type Version struct {
	Chunks []chunk.ID
	Size   int64
}

// Item is the unit of user data.
type Item struct {
	ID          string
	Name        string
	ContentType string
	// EventDate is the date the item is about (for a put: the file's mtime).
	EventDate time.Time
	// Created is the wall time of the item's create operation.
	Created  time.Time
	Versions []Version // oldest first; never empty
}

// Current is the item's latest version.
func (it Item) Current() Version { return Version{} }

// NewID returns a new item ID: a ULID (26 Crockford base32 characters)
// whose time part is now, so IDs sort by creation time.
func NewID(now time.Time) string { return "" }

// Create describes a new item.
type Create struct {
	Name        string
	ContentType string
	EventDate   time.Time
	Version     Version
}

// CreateOp returns the operation creating item id; the log stamps its HLC.
func CreateOp(id string, c Create) (oplog.Op, error) { return oplog.Op{}, errNotImplemented }

// RenameOp returns the operation renaming item id.
func RenameOp(id, name string) (oplog.Op, error) { return oplog.Op{}, errNotImplemented }

// Model is the set of items derived from an operation log.
type Model struct{}

// Rebuild applies ops in HLC order (whatever their order in the slice).
// Operations on items that were never created are ignored.
func Rebuild(ops []oplog.Op) (*Model, error) { return &Model{}, errNotImplemented }

// Item returns the item with the given ID.
func (m *Model) Item(id string) (Item, bool) { return Item{}, false }

// Len is the number of items.
func (m *Model) Len() int { return 0 }
