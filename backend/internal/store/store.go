// Package store owns a device's data directory: creating it as a main
// storage, opening it, and reporting what it holds.
//
// Layout of a data directory (grows with later milestones):
//
//	mydata.json   manifest: marks the directory as a mydata store (format, role)
//
// Chunks, the operation log and the index will live in subdirectories next
// to the manifest; callers only ever go through this package.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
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

	errNotImplemented = errors.New("store: not implemented")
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
	return &Store{dir: dir, manifest: m}, nil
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
	return &Store{dir: dir, manifest: m}, nil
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
	return Status{Path: s.dir, Role: s.manifest.Role, Items: 0, BytesUsed: used}, nil
}

// PutInput describes content being put as a new item.
type PutInput struct {
	// Name is the display name (the caller defaults it to the file's base name).
	Name string
	// ModTime is the file's modification time, used as the event date; zero
	// means the time of the put.
	ModTime time.Time
}

// Put stores the content of r as a new item and returns it. The content
// type is detected from the name and the content.
func (s *Store) Put(r io.Reader, in PutInput) (item.Item, error) {
	return item.Item{}, errNotImplemented
}

// Item returns the item with the given ID, or an error wrapping ErrNotFound.
func (s *Store) Item(id string) (item.Item, error) { return item.Item{}, errNotImplemented }

// Get writes the current content of item id to w, or returns an error
// wrapping ErrNotFound (writing nothing).
func (s *Store) Get(id string, w io.Writer) error { return errNotImplemented }

// Rename changes the display name of item id and returns the item.
func (s *Store) Rename(id, name string) (item.Item, error) { return item.Item{}, errNotImplemented }
