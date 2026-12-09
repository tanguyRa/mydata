// Package store owns a device's data directory: creating it as a main
// storage, opening it, and reporting what it holds.
//
// Layout of a data directory (grows with later milestones):
//
//	mydata.json   manifest: marks the directory as a mydata store (format, role)
//	chunks/       the chunk store (package chunk)
//	oplog/        the operation log (package oplog)
//
//	index/        the index (package index): derived, rebuildable, local
//
// Callers only ever go through this package. Items are not stored: every
// read rebuilds the item model from the operation log (package item). The
// index records the log position it was built from and is brought up to
// date from the item model when a query finds it behind the log (or
// missing), so writes never touch it. The update is incremental: only items
// whose indexed state changed are rewritten, and text is read from the
// chunk store and extracted (package extract) only for items whose current
// content changed. Reindex rebuilds it from scratch.
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tanguy/mydata/backend/internal/chunk"
	"github.com/tanguy/mydata/backend/internal/extract"
	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// FormatVersion is the on-disk format written by Init.
const FormatVersion = 1

// RoleMainStorage is the role of a device holding a full replica.
const RoleMainStorage = "main_storage"

const manifestName = "mydata.json"

var (
	// ErrAlreadyInitialised is returned by Init on a directory that already
	// holds a store.
	ErrAlreadyInitialised = errors.New("data directory already holds a mydata store")
	// ErrNotInitialised is returned by Open on a directory with no store.
	ErrNotInitialised = errors.New("data directory holds no mydata store")
	// ErrNotFound is returned for an item ID the store does not hold.
	ErrNotFound = errors.New("no such item")
)

type manifest struct {
	Format int    `json:"format"`
	Role   string `json:"role"`
}

// Store is an opened data directory.
type Store struct {
	dir      string
	manifest manifest
	now      func() time.Time
	chunks   *chunk.Store
	log      *oplog.Log
}

// Status summarises a store.
type Status struct {
	Path      string `json:"path"`
	Role      string `json:"role"`
	Items     int    `json:"items"`
	BytesUsed int64  `json:"bytes_used"`
	// LogicalBytes is the sum of the items' current version sizes.
	LogicalBytes int64 `json:"logical_bytes"`
	// StoredBytes is what the chunks take on disk, after dedup and
	// compression.
	StoredBytes int64 `json:"stored_bytes"`
	// Chunks is the number of distinct chunks stored.
	Chunks int `json:"chunks"`
}

// Option configures an opened store.
type Option func(*Store)

// WithClock sets the wall clock used to stamp operations (default
// time.Now); the CLI passes MYDATA_FAKE_NOW through it.
func WithClock(now func() time.Time) Option {
	return func(s *Store) { s.now = now }
}

// Init creates a main storage in dir, creating dir if needed.
func Init(dir string, opts ...Option) (*Store, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	m := manifest{Format: FormatVersion, Role: RoleMainStorage}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	// O_EXCL makes the "already initialised" check and the write atomic.
	f, err := os.OpenFile(filepath.Join(dir, manifestName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil, ErrAlreadyInitialised
	}
	if err != nil {
		return nil, fmt.Errorf("write manifest: %w", err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		return nil, fmt.Errorf("write manifest: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("write manifest: %w", err)
	}
	return open(dir, m, opts)
}

// Open opens the store in dir.
func Open(dir string, opts ...Option) (*Store, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotInitialised
	}
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	if m.Format != FormatVersion {
		return nil, fmt.Errorf("unsupported store format %d (this binary supports %d)", m.Format, FormatVersion)
	}
	return open(dir, m, opts)
}

func open(dir string, m manifest, opts []Option) (*Store, error) {
	s := &Store{dir: dir, manifest: m, now: time.Now}
	for _, o := range opts {
		o(s)
	}
	var err error
	if s.chunks, err = chunk.Open(filepath.Join(dir, "chunks")); err != nil {
		return nil, err
	}
	if s.log, err = oplog.Open(filepath.Join(dir, "oplog"), s.now); err != nil {
		return nil, err
	}
	return s, nil
}

// model rebuilds the item model from the operation log.
func (s *Store) model() (*item.Model, error) {
	ops, err := s.log.Ops()
	if err != nil {
		return nil, err
	}
	return item.Rebuild(ops)
}

// Path is the absolute path of the data directory.
func (s *Store) Path() string { return s.dir }

// Status reports the store's path, item count, the bytes its data
// directory takes on disk, and the logical (current versions) and stored
// (chunk containers, after dedup and compression) sizes.
func (s *Store) Status() (Status, error) {
	var used int64
	err := filepath.WalkDir(s.dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			used += info.Size()
		}
		return nil
	})
	if err != nil {
		return Status{}, fmt.Errorf("measure data directory: %w", err)
	}
	m, err := s.model()
	if err != nil {
		return Status{}, err
	}
	cs, err := s.chunks.Stats()
	if err != nil {
		return Status{}, err
	}
	return Status{
		Path: s.dir, Role: s.manifest.Role, Items: m.Len(), BytesUsed: used,
		LogicalBytes: m.LogicalBytes(), StoredBytes: cs.StoredBytes, Chunks: cs.Chunks,
	}, nil
}

// PutInput describes content being put as a new item.
type PutInput struct {
	// Name is the display name (the caller defaults it to the file's base name).
	Name string
	// ModTime is the file's modification time, used as the event date; zero
	// means the time of the put.
	ModTime time.Time
	// FileName is the name of the file put, from which the content type and
	// the `ext:` system tag are derived; empty means Name.
	FileName string
	// Source is the `source:` system tag's value (tag.SourceCLI, ...);
	// empty means no source tag.
	Source string
}

// Put stores the content of r as a new item and returns it. The content
// type is detected from the name and the content.
func (s *Store) Put(r io.Reader, in PutInput) (item.Item, error) {
	op, err := s.createOp(r, in, nil, nil)
	if err != nil {
		return item.Item{}, err
	}
	if _, err := s.log.Append(op); err != nil {
		return item.Item{}, err
	}
	return s.Item(op.Item)
}

// createOp stores the content of r and returns the operation creating an
// item holding it (not yet appended), with the system tags derived from in
// plus extraTags, and origin.
func (s *Store) createOp(r io.Reader, in PutInput, extraTags []string, origin *item.Origin) (oplog.Op, error) {
	br := bufio.NewReaderSize(r, 512)
	head, err := br.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return oplog.Op{}, err
	}
	fileName := in.FileName
	if fileName == "" {
		fileName = in.Name
	}
	contentType := detectContentType(fileName, head)
	v, err := s.putContent(br, contentType)
	if err != nil {
		return oplog.Op{}, err
	}
	now := s.now()
	eventDate, dateSource := in.ModTime, item.DateSourceMtime
	if eventDate.IsZero() {
		eventDate, dateSource = now, item.DateSourceIngested
	}
	systemTags := tag.System(fileName, contentType, in.Source)
	if len(extraTags) > 0 {
		systemTags = append(systemTags, extraTags...)
		slices.Sort(systemTags)
		systemTags = slices.Compact(systemTags)
	}
	return item.CreateOp(item.NewID(now), item.Create{
		Name:        in.Name,
		ContentType: contentType,
		EventDate:   eventDate,
		// The event date precedence (PRD): override, source-specific dates
		// (later tickets), mtime, ingestion time.
		EventDateSource: dateSource,
		Version:         v,
		SystemTags:      systemTags,
		Origin:          origin,
	})
}

// textTypes refines a sniffed text/plain by extension, for text formats
// http.DetectContentType cannot tell apart. Kept in code rather than read
// from the system's mime.types so results do not vary between machines.
var textTypes = map[string]string{
	".md":       "text/markdown; charset=utf-8",
	".markdown": "text/markdown; charset=utf-8",
	".csv":      "text/csv; charset=utf-8",
}

func detectContentType(name string, head []byte) string {
	t := http.DetectContentType(head)
	if t == "text/plain; charset=utf-8" {
		if ext, ok := textTypes["."+tag.Ext(name)]; ok {
			return ext
		}
	}
	return t
}

// putContent stores the content of r in chunks and returns it as a
// version of an item of the given content type. The content of a CSV is
// parsed as it streams by, in a goroutine, and its table recorded on the
// version: the header and row count, or the parse error (malformed CSV is
// stored all the same).
func (s *Store) putContent(r io.Reader, contentType string) (item.Version, error) {
	cr := &countingReader{r: r}
	if !isCSV(contentType) {
		ids, err := s.chunks.Put(cr)
		return item.Version{Chunks: ids, Size: cr.n}, err
	}
	pr, pw := io.Pipe()
	tables := make(chan *item.Table, 1)
	go func() {
		t, err := extract.CSVReader(pr)
		io.Copy(io.Discard, pr) // drain past a parse error, so Put goes on
		if err != nil {
			tables <- &item.Table{Error: err.Error()}
			return
		}
		tables <- &item.Table{Columns: t.Columns, Rows: t.Rows}
	}()
	ids, err := s.chunks.Put(io.TeeReader(cr, pw))
	pw.CloseWithError(err) // nil: EOF for the parser
	table := <-tables
	if err != nil {
		return item.Version{}, err
	}
	return item.Version{Chunks: ids, Size: cr.n, Table: table}, nil
}

func isCSV(contentType string) bool {
	mt, _, _ := strings.Cut(contentType, ";")
	return strings.EqualFold(strings.TrimSpace(mt), "text/csv")
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Item returns the item with the given ID, or an error wrapping ErrNotFound.
func (s *Store) Item(id string) (item.Item, error) {
	m, err := s.model()
	if err != nil {
		return item.Item{}, err
	}
	it, ok := m.Item(id)
	if !ok {
		return item.Item{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return it, nil
}

// Get writes the current content of item id to w, or returns an error
// wrapping ErrNotFound (writing nothing).
func (s *Store) Get(id string, w io.Writer) error {
	it, err := s.Item(id)
	if err != nil {
		return err
	}
	return s.chunks.Get(it.Current().Chunks, w)
}

// Rename changes the display name of item id and returns the item.
func (s *Store) Rename(id, name string) (item.Item, error) {
	return s.appendItemOp(id, func() (oplog.Op, error) { return item.RenameOp(id, name) })
}

// ErrVersionNotFound is returned for a version number an item does not
// have (versions are numbered from 1, oldest first).
var ErrVersionNotFound = errors.New("no such version")

// PutVersion stores the content of r as a new current version of item id
// and returns the item. If the content is identical to the current
// version, nothing is stored or logged and added is false. An unknown id
// returns an error wrapping ErrNotFound.
//
// The item keeps its name, content type and event date: a version only
// changes the content.
func (s *Store) PutVersion(id string, r io.Reader) (it item.Item, added bool, err error) {
	if it, err = s.Item(id); err != nil {
		return item.Item{}, false, err
	}
	// Chunking is deterministic, so identical bytes give the identical
	// chunk list, and storing them again writes nothing (chunks dedup).
	v, err := s.putContent(r, it.ContentType)
	if err != nil {
		return item.Item{}, false, err
	}
	if it.Current().SameContent(v) {
		return it, false, nil
	}
	op, err := item.VersionOp(id, v)
	if err != nil {
		return item.Item{}, false, err
	}
	if _, err := s.log.Append(op); err != nil {
		return item.Item{}, false, err
	}
	it, err = s.Item(id)
	return it, err == nil, err
}

// GetVersion writes version n (1-based) of item id to w. It returns an
// error wrapping ErrNotFound for an unknown item and ErrVersionNotFound
// for an unknown version, writing nothing.
func (s *Store) GetVersion(id string, n int, w io.Writer) error {
	it, err := s.Item(id)
	if err != nil {
		return err
	}
	v, err := Version(it, n)
	if err != nil {
		return err
	}
	return s.chunks.Get(v.Chunks, w)
}

// Version returns version n (1-based) of it, or an error wrapping
// ErrVersionNotFound.
func Version(it item.Item, n int) (item.Version, error) {
	if n < 1 || n > len(it.Versions) {
		return item.Version{}, fmt.Errorf("%w: %d of %s (it has %d)", ErrVersionNotFound, n, it.ID, len(it.Versions))
	}
	return it.Versions[n-1], nil
}

// Tag adds user tags to item id and returns the item. Tags are normalised
// (package tag); an error wrapping tag.ErrInvalid or tag.ErrSystem (a tag
// in a system namespace) adds none of them.
func (s *Store) Tag(id string, tags []string) (item.Item, error) {
	return s.changeTags(id, tags, item.TagOp)
}

// Untag removes user tags from item id and returns the item; removing a
// tag the item does not carry is a no-op. Removing a system tag fails with
// an error wrapping tag.ErrSystem and removes none of them.
func (s *Store) Untag(id string, tags []string) (item.Item, error) {
	return s.changeTags(id, tags, item.UntagOp)
}

func (s *Store) changeTags(id string, raw []string, newOp func(string, []string) (oplog.Op, error)) (item.Item, error) {
	var tags []string
	for _, r := range raw {
		t, err := tag.Normalize(r)
		if err != nil {
			return item.Item{}, err
		}
		if tag.IsSystem(t) {
			return item.Item{}, fmt.Errorf("%w: %s", tag.ErrSystem, t)
		}
		if !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	if _, err := s.Item(id); err != nil {
		return item.Item{}, err
	}
	if len(tags) == 0 {
		return s.Item(id)
	}
	op, err := newOp(id, tags)
	if err != nil {
		return item.Item{}, err
	}
	if _, err := s.log.Append(op); err != nil {
		return item.Item{}, err
	}
	return s.Item(id)
}

// Tags lists every tag carried by at least one item, with its item count,
// sorted by tag.
func (s *Store) Tags() ([]index.TagCount, error) {
	var tags []index.TagCount
	err := s.withIndex(func(ix *index.Index, _ *item.Model) error {
		var err error
		tags, err = ix.Tags()
		return err
	})
	return tags, err
}

// indexDerivation names how the index is derived from the log (the item
// model's op kinds, the system tags). Bump it when that changes: a binary
// that derives differently then rebuilds an index another one wrote at the
// same log position (an older binary skips op kinds it does not know).
// d2: item.version (the index keeps the current version's size).
// d3: item.link / item.unlink (the links table).
// d4: item.set_date (the event date override and its source).
// d5: the items' text (package extract), searched by full-text terms.
// d6: CSV tables (columns and row counts) and text/csv text.
const indexDerivation = "d6"

// indexDir is the index's directory in the data dir.
const indexDir = "index"

// withIndex opens the index, brings it up to date with the operation log
// and calls f with it and the item model it reflects.
func (s *Store) withIndex(f func(*index.Index, *item.Model) error) (err error) {
	ops, err := s.log.Ops()
	if err != nil {
		return err
	}
	m, err := item.Rebuild(ops)
	if err != nil {
		return err
	}
	ix, err := index.Open(filepath.Join(s.dir, indexDir))
	if err != nil {
		return err
	}
	defer func() {
		if cerr := ix.Close(); err == nil {
			err = cerr
		}
	}()
	// The log position: what the index derives from the log (indexDerivation),
	// the log's length and its last HLC. Ops are only ever appended, so a
	// changed log changes its position.
	pos := fmt.Sprintf("%s %d", indexDerivation, len(ops))
	if n := len(ops); n > 0 {
		pos += fmt.Sprintf(" %d.%d", ops[n-1].HLC.Wall, ops[n-1].HLC.Logical)
	}
	have, err := ix.Position()
	if err != nil {
		return err
	}
	if have != pos {
		// Another derivation may have indexed different rows or text for
		// the same item state: start over. Otherwise only the items that
		// changed since are re-derived (index.Sync).
		if derivation, _, _ := strings.Cut(have, " "); derivation != indexDerivation {
			if err := ix.ReplaceDocs(nil, ""); err != nil {
				return err
			}
		}
		if err := ix.Sync(m.Items(), pos, texts{s}); err != nil {
			return err
		}
	}
	return f(ix, m)
}
