// Package store owns a device's data directory: creating it as a main
// storage, opening it, and reporting what it holds.
//
// Layout of a data directory (grows with later milestones):
//
//	mydata.json   manifest: marks the directory as a mydata store (format, role)
//	chunks/       the chunk store (package chunk)
//	oplog/        the operation log (package oplog)
//
// The index will live in a subdirectory next to these; callers only ever go
// through this package. Items are not stored: every read rebuilds the item
// model from the operation log (package item).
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
	"time"

	"github.com/tanguy/mydata/backend/internal/chunk"
	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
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

// Status reports the store's path, item count and the bytes its data
// directory takes on disk.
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
	return Status{Path: s.dir, Role: s.manifest.Role, Items: m.Len(), BytesUsed: used}, nil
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
	br := bufio.NewReaderSize(r, 512)
	head, err := br.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return item.Item{}, err
	}
	contentType := detectContentType(in.Name, head)
	cr := &countingReader{r: br}
	ids, err := s.chunks.Put(cr)
	if err != nil {
		return item.Item{}, err
	}
	now := s.now()
	eventDate := in.ModTime
	if eventDate.IsZero() {
		eventDate = now
	}
	id := item.NewID(now)
	op, err := item.CreateOp(id, item.Create{
		Name:        in.Name,
		ContentType: contentType,
		EventDate:   eventDate,
		Version:     item.Version{Chunks: ids, Size: cr.n},
	})
	if err != nil {
		return item.Item{}, err
	}
	if _, err := s.log.Append(op); err != nil {
		return item.Item{}, err
	}
	return s.Item(id)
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
		if ext, ok := textTypes[filepath.Ext(name)]; ok {
			return ext
		}
	}
	return t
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
	if _, err := s.Item(id); err != nil {
		return item.Item{}, err
	}
	op, err := item.RenameOp(id, name)
	if err != nil {
		return item.Item{}, err
	}
	if _, err := s.log.Append(op); err != nil {
		return item.Item{}, err
	}
	return s.Item(id)
}

// Tag adds user tags to item id and returns the item. Tags are normalised
// (package tag); an error wrapping tag.ErrInvalid or tag.ErrSystem (a tag
// in a system namespace) adds none of them.
// TODO(M1-04): stub written in the RED phase.
func (s *Store) Tag(id string, tags []string) (item.Item, error) {
	return s.Item(id)
}

// Untag removes user tags from item id and returns the item; removing a
// tag the item does not carry is a no-op. Removing a system tag fails with
// an error wrapping tag.ErrSystem and removes none of them.
// TODO(M1-04): stub written in the RED phase.
func (s *Store) Untag(id string, tags []string) (item.Item, error) {
	return s.Item(id)
}

// Find returns the items matching every term (see package index), sorted
// by ID. A term it cannot parse is an error wrapping index.ErrInvalidTerm.
// TODO(M1-04): stub written in the RED phase.
func (s *Store) Find(terms []string) ([]item.Item, error) {
	return nil, nil
}

// Tags lists every tag carried by at least one item, with its item count,
// sorted by tag.
// TODO(M1-04): stub written in the RED phase.
func (s *Store) Tags() ([]index.TagCount, error) {
	return nil, nil
}
