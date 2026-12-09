// Package item is the item model: items, their versions and names, as a
// projection of the operation log (PRD working assumption 3). Nothing here
// is stored; Rebuild derives the model from the log's operations.
//
// Operation kinds defined here (the log's Op.Kind):
//   - item.create: a new item with its first version
//   - item.rename: a new display name (last writer, by HLC, wins)
//   - item.tag / item.untag: add or remove user tags (an add/remove set)
//
// Operation bodies are JSON (createBody, renameBody); chunk IDs are hex.
// Unknown kinds are skipped, so an older binary can rebuild a log written
// by a newer one.
package item

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/tanguy/mydata/backend/internal/chunk"
	"github.com/tanguy/mydata/backend/internal/oplog"
)

// Operation kinds.
const (
	KindCreate = "item.create"
	KindRename = "item.rename"
	KindTag    = "item.tag"
	KindUntag  = "item.untag"
)

// Version is one immutable state of an item's content.
type Version struct {
	Chunks []chunk.ID `json:"chunks"`
	Size   int64      `json:"size"`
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
	// Tags are the user tags, sorted.
	Tags []string
	// SystemTags are the system tags derived on put, sorted.
	SystemTags []string
}

// Current is the item's latest version.
func (it Item) Current() Version {
	if len(it.Versions) == 0 {
		return Version{}
	}
	return it.Versions[len(it.Versions)-1]
}

// crockford is the ULID alphabet (Crockford's base32).
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewID returns a new item ID: a ULID (26 Crockford base32 characters)
// whose time part is now, so IDs sort by creation time.
func NewID(now time.Time) string {
	// 128 bits: 48-bit Unix milliseconds, then 80 random bits.
	var b [16]byte
	ms := uint64(now.UnixMilli())
	for i := 0; i < 6; i++ {
		b[i] = byte(ms >> (40 - 8*i))
	}
	if _, err := rand.Read(b[6:]); err != nil {
		panic(fmt.Sprintf("item: read random: %v", err)) // crypto/rand does not fail on supported platforms
	}
	// Encode 130 bits (2 leading zero bits + 128) as 26 groups of 5 bits.
	var out [26]byte
	for i := 0; i < 26; i++ {
		bit := i*5 - 2 // position of the group's first bit in b
		var v int
		for j := 0; j < 5; j++ {
			p := bit + j
			v <<= 1
			if p >= 0 && b[p/8]&(0x80>>(p%8)) != 0 {
				v |= 1
			}
		}
		out[i] = crockford[v]
	}
	return string(out[:])
}

// Create describes a new item.
type Create struct {
	Name        string
	ContentType string
	EventDate   time.Time
	Version     Version
	// SystemTags are the system tags derived on put (package tag).
	SystemTags []string
}

type createBody struct {
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	EventDate   time.Time `json:"event_date"`
	Version     Version   `json:"version"`
}

type renameBody struct {
	Name string `json:"name"`
}

func newOp(kind, id string, body any) (oplog.Op, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return oplog.Op{}, fmt.Errorf("item: encode %s: %w", kind, err)
	}
	return oplog.Op{Kind: kind, Item: id, Body: b}, nil
}

// CreateOp returns the operation creating item id; the log stamps its HLC.
func CreateOp(id string, c Create) (oplog.Op, error) {
	return newOp(KindCreate, id, createBody{Name: c.Name, ContentType: c.ContentType, EventDate: c.EventDate.UTC(), Version: c.Version})
}

// RenameOp returns the operation renaming item id.
func RenameOp(id, name string) (oplog.Op, error) {
	return newOp(KindRename, id, renameBody{Name: name})
}

// TagOp returns the operation adding user tags (already normalised) to
// item id.
// TODO(M1-04): stub written in the RED phase.
func TagOp(id string, tags []string) (oplog.Op, error) {
	return oplog.Op{}, nil
}

// UntagOp returns the operation removing user tags from item id.
// TODO(M1-04): stub written in the RED phase.
func UntagOp(id string, tags []string) (oplog.Op, error) {
	return oplog.Op{}, nil
}

// Model is the set of items derived from an operation log.
type Model struct {
	items map[string]*Item
}

// Rebuild applies ops in HLC order (whatever their order in the slice).
// Operations on items that were never created are ignored.
func Rebuild(ops []oplog.Op) (*Model, error) {
	sorted := append([]oplog.Op(nil), ops...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].HLC.Less(sorted[j].HLC) })
	m := &Model{items: map[string]*Item{}}
	for _, op := range sorted {
		if err := m.apply(op); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (m *Model) apply(op oplog.Op) error {
	switch op.Kind {
	case KindCreate:
		if _, ok := m.items[op.Item]; ok {
			return nil // an item is created once; replays are no-ops
		}
		var b createBody
		if err := json.Unmarshal(op.Body, &b); err != nil {
			return fmt.Errorf("item: decode %s of %s: %w", op.Kind, op.Item, err)
		}
		m.items[op.Item] = &Item{
			ID:          op.Item,
			Name:        b.Name,
			ContentType: b.ContentType,
			EventDate:   b.EventDate,
			Created:     op.HLC.Time(),
			Versions:    []Version{b.Version},
		}
	case KindRename:
		it, ok := m.items[op.Item]
		if !ok {
			return nil
		}
		var b renameBody
		if err := json.Unmarshal(op.Body, &b); err != nil {
			return fmt.Errorf("item: decode %s of %s: %w", op.Kind, op.Item, err)
		}
		it.Name = b.Name
	}
	return nil
}

// Item returns the item with the given ID.
func (m *Model) Item(id string) (Item, bool) {
	it, ok := m.items[id]
	if !ok {
		return Item{}, false
	}
	c := *it
	c.Versions = append([]Version(nil), it.Versions...)
	return c, true
}

// Items returns every item, sorted by ID.
// TODO(M1-04): stub written in the RED phase.
func (m *Model) Items() []Item {
	return nil
}

// Len is the number of items.
func (m *Model) Len() int { return len(m.items) }
