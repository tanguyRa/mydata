// Package item is the item model: items, their versions and names, as a
// projection of the operation log (PRD working assumption 3). Nothing here
// is stored; Rebuild derives the model from the log's operations.
//
// Operation kinds defined here (the log's Op.Kind):
//   - item.create: a new item with its first version
//   - item.rename: a new display name (last writer, by HLC, wins)
//   - item.version: a new current version of an existing item
//   - item.tag / item.untag: add or remove user tags (an add/remove set)
//   - item.set_date: set or clear the user's event date override (last
//     writer, by HLC, wins; clearing restores the date it would have
//     without one)
//   - item.link / item.unlink: add or remove a typed link to another item
//     (an add/remove set keyed by target and type; filed under the source)
//
// Operation bodies are JSON (createBody, renameBody, Version, tagsBody);
// chunk IDs are hex. System tags travel in item.create: they are derived
// once, on put (a later version keeps them). So does the origin of an
// imported file (Origin: import root and relative path), the key that
// makes re-importing a folder idempotent.
// Content-derived metadata travels in the Version (in item.create and
// item.version): `derived_tags` and `content_date`, computed from the
// version's content when it is stored (package extract), so the model
// derives an item's derived tags and content date from its current version
// without reading chunks. Both are omitted when the content declares
// nothing (format decision, to freeze in #16; versions stored before M1-08
// carry none).
// A CSV version carries its table (header, row count or parse error) in
// its Version body, derived once on put: format decision to confirm in the
// format freeze (#16), as it puts extractor output in the log (the
// alternative is deriving it in the index from the content).
// User tags are an add/remove set (ADR-0004): replayed in HLC order, the
// latest of a tag's item.tag and item.untag decides whether the item
// carries it.
//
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
	// KindVersion appends a version (body: a Version) to an existing item.
	KindVersion = "item.version"
	KindTag     = "item.tag"
	KindUntag   = "item.untag"
)

// Version is one immutable state of an item's content.
type Version struct {
	Chunks []chunk.ID `json:"chunks"`
	Size   int64      `json:"size"`
	// DerivedTags and ContentDate are what the version's content declares
	// (package extract: Markdown front matter and #hashtags), derived once
	// when the version is stored; absent when it declares nothing.
	DerivedTags []string   `json:"derived_tags,omitempty"`
	ContentDate *time.Time `json:"content_date,omitempty"`
	// Table is what the CSV extractor found in a CSV version's content (nil
	// for other content).
	Table *Table `json:"table,omitempty"`
	// Created is the wall time of the operation that added the version; it
	// is not part of operation bodies (Rebuild sets it from the op's HLC).
	Created time.Time `json:"-"`
}

// SameContent reports whether v and o hold the same bytes. Chunking is
// deterministic, so equal content always has equal chunk lists.
func (v Version) SameContent(o Version) bool {
	if v.Size != o.Size || len(v.Chunks) != len(o.Chunks) {
		return false
	}
	for i := range v.Chunks {
		if v.Chunks[i] != o.Chunks[i] {
			return false
		}
	}
	return true
}

// Item is the unit of user data.
type Item struct {
	ID          string
	Name        string
	ContentType string
	// EventDate is the date the item is about (for a put: the file's mtime).
	EventDate time.Time
	// EventDateSource is where EventDate comes from: DateSourceOverride,
	// DateSourceContent, DateSourceMtime or DateSourceIngested.
	EventDateSource string
	// Created is the wall time of the item's create operation.
	Created  time.Time
	Versions []Version // oldest first; never empty
	// Tags are the user tags, sorted.
	Tags []string
	// SystemTags are the system tags derived on put, sorted.
	SystemTags []string
	// DerivedTags are the tags derived from the current version's content
	// (Markdown front matter `tags:` and #hashtags, package extract),
	// sorted; recomputed with each version, never untagged by the user.
	DerivedTags []string
	// Origin is where an imported item comes from; nil for other items.
	Origin *Origin
	// LinksOut are the links from this item, LinksIn those to it; each
	// sorted by type, then by the other item's ID.
	LinksOut []Link
	LinksIn  []Link
}

// Origin is the file an item was imported from (`mydata import`): the
// import root's identity (its absolute path, symlinks resolved) and the
// file's path relative to it, `/`-separated. Together they are the
// idempotence key of an import.
type Origin struct {
	Root string `json:"root"`
	Path string `json:"path"`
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
	// EventDateSource is where EventDate comes from (DateSourceMtime or
	// DateSourceIngested).
	EventDateSource string
	Version         Version
	// SystemTags are the system tags derived on put (package tag).
	SystemTags []string
	// Origin is set for an imported file.
	Origin *Origin
}

type createBody struct {
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	EventDate   time.Time `json:"event_date"`
	// EventDateSource is absent from logs written before M1-05: mtime.
	EventDateSource string   `json:"event_date_source,omitempty"`
	Version         Version  `json:"version"`
	SystemTags      []string `json:"system_tags,omitempty"`
	Origin          *Origin  `json:"origin,omitempty"`
}

type tagsBody struct {
	Tags []string `json:"tags"`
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
	return newOp(KindCreate, id, createBody{Name: c.Name, ContentType: c.ContentType, EventDate: c.EventDate.UTC(), EventDateSource: c.EventDateSource, Version: c.Version, SystemTags: c.SystemTags, Origin: c.Origin})
}

// RenameOp returns the operation renaming item id.
func RenameOp(id, name string) (oplog.Op, error) {
	return newOp(KindRename, id, renameBody{Name: name})
}

// VersionOp returns the operation adding v as the new current version of
// item id.
func VersionOp(id string, v Version) (oplog.Op, error) {
	return newOp(KindVersion, id, v)
}

// TagOp returns the operation adding user tags (already normalised) to
// item id.
func TagOp(id string, tags []string) (oplog.Op, error) {
	return newOp(KindTag, id, tagsBody{Tags: tags})
}

// UntagOp returns the operation removing user tags from item id.
func UntagOp(id string, tags []string) (oplog.Op, error) {
	return newOp(KindUntag, id, tagsBody{Tags: tags})
}

// Model is the set of items derived from an operation log.
type Model struct {
	items map[string]*entry
	links map[Link]bool // the replayed link set, ends not yet checked
}

// entry is an item being rebuilt: its user tags and links are kept as
// sets, and the event date it was created with is kept to be restored when
// an override is cleared.
type entry struct {
	Item
	tags       map[string]bool
	out, in    map[Link]bool
	baseDate   time.Time
	baseSource string
	override   *time.Time // the user's event date override
}

// Rebuild applies ops in HLC order (whatever their order in the slice).
// Operations on items that were never created are ignored; for links,
// "never created" is judged after the whole log is replayed.
func Rebuild(ops []oplog.Op) (*Model, error) {
	sorted := append([]oplog.Op(nil), ops...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].HLC.Less(sorted[j].HLC) })
	m := &Model{items: map[string]*entry{}, links: map[Link]bool{}}
	for _, op := range sorted {
		if err := m.apply(op); err != nil {
			return nil, err
		}
	}
	m.attachLinks()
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
		source := b.EventDateSource
		if source == "" {
			source = DateSourceMtime
		}
		v := b.Version
		v.Created = op.HLC.Time()
		m.items[op.Item] = &entry{Item: Item{
			ID:              op.Item,
			Name:            b.Name,
			ContentType:     b.ContentType,
			EventDate:       b.EventDate,
			EventDateSource: source,
			Created:         op.HLC.Time(),
			Versions:        []Version{v},
			SystemTags:      b.SystemTags,
			Origin:          b.Origin,
		}, tags: map[string]bool{}, out: map[Link]bool{}, in: map[Link]bool{},
			baseDate: b.EventDate, baseSource: source}
		m.items[op.Item].resolveDate()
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
	case KindVersion:
		it, ok := m.items[op.Item]
		if !ok {
			return nil
		}
		var v Version
		if err := json.Unmarshal(op.Body, &v); err != nil {
			return fmt.Errorf("item: decode %s of %s: %w", op.Kind, op.Item, err)
		}
		v.Created = op.HLC.Time()
		it.Versions = append(it.Versions, v)
		it.resolveDate()
	case KindTag, KindUntag:
		it, ok := m.items[op.Item]
		if !ok {
			return nil
		}
		var b tagsBody
		if err := json.Unmarshal(op.Body, &b); err != nil {
			return fmt.Errorf("item: decode %s of %s: %w", op.Kind, op.Item, err)
		}
		for _, t := range b.Tags {
			if op.Kind == KindTag {
				it.tags[t] = true
			} else {
				delete(it.tags, t)
			}
		}
	case KindSetDate:
		it, ok := m.items[op.Item]
		if !ok {
			return nil
		}
		var b setDateBody
		if err := json.Unmarshal(op.Body, &b); err != nil {
			return fmt.Errorf("item: decode %s of %s: %w", op.Kind, op.Item, err)
		}
		it.applySetDate(b)
	case KindLink, KindUnlink:
		return m.applyLink(op)
	}
	return nil
}

// Item returns the item with the given ID.
func (m *Model) Item(id string) (Item, bool) {
	it, ok := m.items[id]
	if !ok {
		return Item{}, false
	}
	return it.snapshot(), true
}

// snapshot is a copy of the item that shares nothing with the model.
func (e *entry) snapshot() Item {
	c := e.Item
	c.Versions = append([]Version(nil), e.Versions...)
	c.SystemTags = append([]string(nil), e.SystemTags...)
	c.DerivedTags = append([]string(nil), e.Current().DerivedTags...)
	if e.Origin != nil {
		o := *e.Origin
		c.Origin = &o
	}
	c.Tags = make([]string, 0, len(e.tags))
	for t := range e.tags {
		c.Tags = append(c.Tags, t)
	}
	sort.Strings(c.Tags)
	c.LinksOut = sortedLinks(e.out, true)
	c.LinksIn = sortedLinks(e.in, false)
	return c
}

// Items returns every item, sorted by ID.
func (m *Model) Items() []Item {
	out := make([]Item, 0, len(m.items))
	for _, e := range m.items {
		out = append(out, e.snapshot())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Len is the number of items.
func (m *Model) Len() int { return len(m.items) }

// LogicalBytes is the sum of the items' current version sizes.
func (m *Model) LogicalBytes() int64 {
	var n int64
	for _, it := range m.items {
		n += it.Current().Size
	}
	return n
}
