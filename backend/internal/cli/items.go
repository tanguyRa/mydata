package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// itemResult is an item's metadata, as printed by put, show and rename.
type itemResult struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
	EventDate   string `json:"event_date"`
	// EventDateSource is where EventDate comes from: override, content,
	// mtime or ingested.
	EventDateSource string `json:"event_date_source"`
	CreatedAt       string `json:"created_at"`
	Versions        int    `json:"versions"`
	// Tags are the user tags; DerivedTags those the current version's
	// content declares (Markdown); SystemTags those derived on put.
	Tags        []string `json:"tags"`
	DerivedTags []string `json:"derived_tags"`
	SystemTags  []string `json:"system_tags"`
	// Chunks is the current version's chunk count.
	Chunks int `json:"chunks"`
	// Columns and Rows are a CSV's header and data row count (current
	// version); ParseError says why a CSV did not parse instead. All three
	// are absent for other items.
	Columns    []string `json:"columns,omitempty"`
	Rows       *int     `json:"rows,omitempty"`
	ParseError string   `json:"parse_error,omitempty"`
	// Origin is the file an imported item comes from (absent otherwise).
	Origin *item.Origin `json:"origin,omitempty"`
}

func newItemResult(it item.Item) itemResult {
	r := itemResult{
		ID:              it.ID,
		Name:            it.Name,
		Size:            it.Current().Size,
		ContentType:     it.ContentType,
		EventDate:       it.EventDate.UTC().Format(time.RFC3339),
		EventDateSource: it.EventDateSource,
		CreatedAt:       it.Created.UTC().Format(time.RFC3339),
		Versions:        len(it.Versions),
		Tags:            nonNil(it.Tags),
		DerivedTags:     nonNil(it.DerivedTags),
		SystemTags:      nonNil(it.SystemTags),
		Chunks:          len(it.Current().Chunks),
		Origin:          it.Origin,
	}
	if t := it.Current().Table; t != nil {
		if t.Error != "" {
			r.ParseError = t.Error
		} else {
			rows := t.Rows
			r.Columns, r.Rows = nonNil(t.Columns), &rows
		}
	}
	return r
}

// nonNil makes an empty list marshal as [] rather than null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (r itemResult) human(w io.Writer) {
	fmt.Fprintf(w, "ID:           %s\n", r.ID)
	fmt.Fprintf(w, "Name:         %s\n", r.Name)
	fmt.Fprintf(w, "Size:         %d bytes\n", r.Size)
	fmt.Fprintf(w, "Content type: %s\n", r.ContentType)
	fmt.Fprintf(w, "Event date:   %s (%s)\n", r.EventDate, r.EventDateSource)
	fmt.Fprintf(w, "Created:      %s\n", r.CreatedAt)
	fmt.Fprintf(w, "Versions:     %d\n", r.Versions)
	fmt.Fprintf(w, "Tags:         %s\n", strings.Join(r.Tags, " "))
	fmt.Fprintf(w, "Derived tags: %s\n", strings.Join(r.DerivedTags, " "))
	fmt.Fprintf(w, "System tags:  %s\n", strings.Join(r.SystemTags, " "))
	fmt.Fprintf(w, "Chunks:       %d\n", r.Chunks)
	if r.Rows != nil {
		fmt.Fprintf(w, "Columns:      %s\n", strings.Join(r.Columns, ", "))
		fmt.Fprintf(w, "Rows:         %d\n", *r.Rows)
	}
	if r.ParseError != "" {
		fmt.Fprintf(w, "CSV:          parse error: %s\n", r.ParseError)
	}
	if r.Origin != nil {
		fmt.Fprintf(w, "Origin:       %s\n", filepath.Join(r.Origin.Root, filepath.FromSlash(r.Origin.Path)))
	}
}

// putResult prints only the item's ID in human mode, so scripts can
// capture it. Unchanged reports a put --item of the current content,
// which adds no version.
type putResult struct {
	itemResult
	Unchanged bool `json:"unchanged"`
}

func (r putResult) human(w io.Writer) { fmt.Fprintln(w, r.ID) }

// itemError maps the store's not-found error to the not_found code.
func itemError(err error, id string) error {
	if errors.Is(err, store.ErrNotFound) {
		return newError(codeNotFound, "no item with ID %q", id)
	}
	return err
}

// put

func runPut(e *env, args []string) (result, error) {
	fs := flags("put")
	name := fs.String("name", "", "display name (default: the file's base name)")
	itemID := fs.String("item", "", "store the file as a new version of this item")
	pos, err := parseFlags(fs, args, 1, 1)
	if err != nil {
		return nil, err
	}
	if *itemID != "" && *name != "" {
		return nil, usageError("put: --name cannot be used with --item (a new version keeps the item's name; use rename)")
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	path := pos[0]
	f, err := os.Open(path)
	if err != nil {
		return nil, newError(codeFileError, "%v", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, newError(codeFileError, "%v", err)
	}
	if !info.Mode().IsRegular() {
		return nil, newError(codeFileError, "%s is not a regular file", path)
	}
	if *itemID != "" {
		return putVersion(e, s, *itemID, f)
	}
	in := store.PutInput{Name: *name, ModTime: info.ModTime(), FileName: filepath.Base(path), Source: tag.SourceCLI}
	if in.Name == "" {
		in.Name = filepath.Base(path)
	}
	it, err := s.Put(f, in)
	if err != nil {
		return nil, err
	}
	return putResult{itemResult: newItemResult(it)}, nil
}

// get

func runGet(e *env, args []string) (result, error) {
	fs := flags("get")
	out := fs.String("o", "", "write to this file instead of stdout")
	version := versionFlag(fs)
	pos, err := parseFlags(fs, args, 1, 1)
	if err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	id := pos[0]
	if n, ok := version(); ok {
		return getVersion(s, id, n, *out, e.stdout)
	}
	if *out == "" {
		return nil, itemError(s.Get(id, e.stdout), id)
	}
	// Check the item first so a not-found get creates no file.
	if _, err := s.Item(id); err != nil {
		return nil, itemError(err, id)
	}
	return nil, writeFileAtomic(*out, func(w io.Writer) error { return s.Get(id, w) })
}

// writeFileAtomic writes path through a temporary file renamed into place,
// so a failed get leaves no partial file.
func writeFileAtomic(path string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return newError(codeFileError, "%v", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op once renamed
	if err := write(f); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return newError(codeFileError, "%v", err)
	}
	// CreateTemp makes 0600 files; give the output ordinary permissions,
	// or keep those of the file being replaced.
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return newError(codeFileError, "%v", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return newError(codeFileError, "%v", err)
	}
	return nil
}

// show

func runShow(e *env, args []string) (result, error) {
	pos, err := parseFlags(flags("show"), args, 1, 1)
	if err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	it, err := s.Item(pos[0])
	if err != nil {
		return nil, itemError(err, pos[0])
	}
	return newShowResult(s, it)
}

// rename

type renameResult struct{ itemResult }

func (r renameResult) human(w io.Writer) { fmt.Fprintf(w, "Renamed %s to %q\n", r.ID, r.Name) }

func runRename(e *env, args []string) (result, error) {
	pos, err := parseFlags(flags("rename"), args, 2, 2)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(pos[1]) == "" {
		return nil, usageError("rename: the name must not be empty")
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	it, err := s.Rename(pos[0], pos[1])
	if err != nil {
		return nil, itemError(err, pos[0])
	}
	return renameResult{newItemResult(it)}, nil
}
