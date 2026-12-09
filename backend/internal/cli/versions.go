package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/tanguy/mydata/backend/internal/diff"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
)

// Versions are numbered from 1, oldest first; the last one is current.

// versionError maps the store's not-found errors to the not_found code.
func versionError(err error, id string, n int) error {
	if errors.Is(err, store.ErrVersionNotFound) {
		return newError(codeNotFound, "item %s has no version %d", id, n)
	}
	return itemError(err, id)
}

// versionFlag adds --version to fs; the returned func reports its value
// and whether it was given (so --version 0 is not "the current one").
func versionFlag(fs *flag.FlagSet) func() (int, bool) {
	n := fs.Int("version", 0, "version number (default: the current one)")
	return func() (int, bool) {
		set := false
		fs.Visit(func(f *flag.Flag) { set = set || f.Name == "version" })
		return *n, set
	}
}

// put --item

// putVersion stores r as a new version of item id. Identical content adds
// no version: the result says unchanged, and human mode notes it on
// stderr (stdout still has only the ID).
func putVersion(e *env, s *store.Store, id string, r io.Reader) (result, error) {
	it, added, err := s.PutVersion(id, r)
	if err != nil {
		return nil, itemError(err, id)
	}
	if !added && !e.json {
		fmt.Fprintf(e.stderr, "mydata: content unchanged, no new version of %s\n", id)
	}
	return putResult{itemResult: newItemResult(it), Unchanged: !added}, nil
}

// get --version

func getVersion(s *store.Store, id string, n int, out string, stdout io.Writer) (result, error) {
	if out == "" {
		return nil, versionError(s.GetVersion(id, n, stdout), id, n)
	}
	// Check the version first so a not-found get creates no file.
	it, err := s.Item(id)
	if err == nil {
		_, err = store.Version(it, n)
	}
	if err != nil {
		return nil, versionError(err, id, n)
	}
	return nil, writeFileAtomic(out, func(w io.Writer) error { return s.GetVersion(id, n, w) })
}

// versions

type versionEntry struct {
	Number    int    `json:"number"`
	CreatedAt string `json:"created_at"`
	Size      int64  `json:"size"`
	Current   bool   `json:"current"`
}

type versionsResult struct {
	ID       string         `json:"id"`
	Versions []versionEntry `json:"versions"`
}

func (r versionsResult) human(w io.Writer) {
	for _, v := range r.Versions {
		mark := ""
		if v.Current {
			mark = "  current"
		}
		fmt.Fprintf(w, "%3d  %s  %12d bytes%s\n", v.Number, v.CreatedAt, v.Size, mark)
	}
}

func runVersions(e *env, args []string) (result, error) {
	pos, err := parseFlags(flags("versions"), args, 1, 1)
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
	r := versionsResult{ID: it.ID}
	for i, v := range it.Versions {
		r.Versions = append(r.Versions, versionEntry{
			Number:    i + 1,
			CreatedAt: v.Created.UTC().Format(time.RFC3339),
			Size:      v.Size,
			Current:   i == len(it.Versions)-1,
		})
	}
	return r, nil
}

// diff

type diffResult struct {
	ID       string `json:"id"`
	From     int    `json:"from"`
	To       int    `json:"to"`
	Binary   bool   `json:"binary"`
	FromSize int64  `json:"from_size"`
	ToSize   int64  `json:"to_size"`
	// Diff is the unified line diff of text versions ("" when they are
	// equal, and for binary versions).
	Diff string `json:"diff"`
	same bool
}

func (r diffResult) human(w io.Writer) {
	switch {
	case !r.Binary:
		io.WriteString(w, r.Diff)
	case r.same:
	case r.FromSize != r.ToSize:
		fmt.Fprintf(w, "binary, sizes differ: version %d is %d bytes, version %d is %d bytes\n", r.From, r.FromSize, r.To, r.ToSize)
	default:
		fmt.Fprintf(w, "binary, versions %d and %d differ (same size, %d bytes)\n", r.From, r.To, r.FromSize)
	}
}

// runDiff compares two versions: `diff <id>` the previous and the current
// one (an item with a single version is compared with itself: no diff),
// `diff <id> <v1>` v1 and the current one, `diff <id> <v1> <v2>` v1 and v2.
func runDiff(e *env, args []string) (result, error) {
	pos, err := parseFlags(flags("diff"), args, 1, 3)
	if err != nil {
		return nil, err
	}
	nums := make([]int, 0, 2)
	for _, a := range pos[1:] {
		n, err := strconv.Atoi(a)
		if err != nil {
			return nil, usageError("diff: version %q is not a number", a)
		}
		nums = append(nums, n)
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	id := pos[0]
	it, err := s.Item(id)
	if err != nil {
		return nil, itemError(err, id)
	}
	to := len(it.Versions)
	from := max(1, to-1)
	switch len(nums) {
	case 1:
		from = nums[0]
	case 2:
		from, to = nums[0], nums[1]
	}
	var vs [2]item.Version
	for i, n := range []int{from, to} {
		if vs[i], err = store.Version(it, n); err != nil {
			return nil, versionError(err, id, n)
		}
	}
	r := diffResult{ID: id, From: from, To: to, FromSize: vs[0].Size, ToSize: vs[1].Size, same: vs[0].SameContent(vs[1])}
	for _, n := range []int{from, to} {
		bin, err := isBinary(s, id, n)
		if err != nil {
			return nil, err
		}
		r.Binary = r.Binary || bin
	}
	if r.Binary || r.same {
		return r, nil
	}
	var a, b bytes.Buffer
	if err := s.GetVersion(id, from, &a); err != nil {
		return nil, err
	}
	if err := s.GetVersion(id, to, &b); err != nil {
		return nil, err
	}
	r.Diff = diff.Unified(diffLabel(it, from), diffLabel(it, to), a.Bytes(), b.Bytes())
	return r, nil
}

// diffLabel is a ---/+++ header: the name and version, then (after a tab,
// as GNU diff does) the version's time.
func diffLabel(it item.Item, n int) string {
	return fmt.Sprintf("%s (version %d)\t%s", it.Name, n, it.Versions[n-1].Created.UTC().Format(time.RFC3339))
}

// sniffLen is how much of a version decides whether it is binary.
const sniffLen = 8000

var errSniffed = errors.New("sniffed enough")

// sniffWriter keeps the first sniffLen bytes written, then stops the
// writer with errSniffed.
type sniffWriter struct{ buf []byte }

func (w *sniffWriter) Write(p []byte) (int, error) {
	n := min(len(p), sniffLen-len(w.buf))
	w.buf = append(w.buf, p[:n]...)
	if len(w.buf) == sniffLen {
		return n, errSniffed
	}
	return n, nil
}

// isBinary reports whether version n of item id is binary: its first
// sniffLen bytes hold a NUL byte or are not UTF-8.
func isBinary(s *store.Store, id string, n int) (bool, error) {
	w := &sniffWriter{}
	if err := s.GetVersion(id, n, w); err != nil && !errors.Is(err, errSniffed) {
		return false, err
	}
	head := w.buf
	if bytes.IndexByte(head, 0) >= 0 {
		return true, nil
	}
	if len(head) < sniffLen {
		return !utf8.Valid(head), nil
	}
	// The cut may split a multi-byte character.
	for i := 0; i < utf8.UTFMax; i++ {
		if utf8.Valid(head[:len(head)-i]) {
			return false, nil
		}
	}
	return true, nil
}
