package store_test

import (
	"bytes"
	"errors"
	"math/rand"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/store"
)

var now = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func fixedClock() time.Time { return now }

// newStore initialises a store in a temp dir and returns its dir and the
// store opened with a fixed clock.
func newStore(t *testing.T) (string, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	if _, err := store.Init(dir); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(dir, store.WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	return dir, s
}

func content(t *testing.T, s *store.Store, id string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := s.Get(id, &buf); err != nil {
		t.Fatalf("Get(%s): %v", id, err)
	}
	return buf.Bytes()
}

func binaryData() []byte {
	b := make([]byte, 4261)
	rand.New(rand.NewSource(7)).Read(b)
	b[0], b[1] = 0, 0xff
	return b
}

func TestPutGetRoundTripsTextBinaryAndEmpty(t *testing.T) {
	_, s := newStore(t)
	for name, data := range map[string][]byte{
		"notes.txt": []byte("Shopping list\n- milk\n- café\n"),
		"photo.bin": binaryData(),
		"empty.txt": {},
	} {
		it, err := s.Put(bytes.NewReader(data), store.PutInput{Name: name})
		if err != nil {
			t.Fatalf("Put(%s): %v", name, err)
		}
		if got := content(t, s, it.ID); !bytes.Equal(got, data) {
			t.Errorf("%s: Get returned %d bytes, want the %d put", name, len(got), len(data))
		}
	}
}

func TestPutRecordsTheItemMetadata(t *testing.T) {
	_, s := newStore(t)
	mtime := time.Date(2025, 12, 31, 8, 30, 0, 0, time.UTC)
	it, err := s.Put(strings.NewReader("# Report\n\nQuarterly numbers.\n"), store.PutInput{Name: "report.md", ModTime: mtime})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`).MatchString(it.ID) {
		t.Errorf("ID %q is not a ULID", it.ID)
	}
	got, err := s.Item(it.ID)
	if err != nil {
		t.Fatalf("Item: %v", err)
	}
	if got.ID != it.ID || got.Name != "report.md" || got.Current().Size != 29 || len(got.Versions) != 1 {
		t.Errorf("unexpected item %+v", got)
	}
	if !got.EventDate.Equal(mtime) {
		t.Errorf("EventDate = %v, want the file mtime %v", got.EventDate, mtime)
	}
	if !got.Created.Equal(now) {
		t.Errorf("Created = %v, want the clock's %v", got.Created, now)
	}
	if !strings.HasPrefix(got.ContentType, "text/") {
		t.Errorf("ContentType = %q, want a text type", got.ContentType)
	}
}

func TestContentTypeAndDefaultEventDate(t *testing.T) {
	_, s := newStore(t)
	txt, err := s.Put(strings.NewReader("plain words\n"), store.PutInput{Name: "notes.txt"})
	if err != nil {
		t.Fatal(err)
	}
	bin, err := s.Put(bytes.NewReader(binaryData()), store.PutInput{Name: "photo.bin"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(txt.ContentType, "text/plain") {
		t.Errorf("text ContentType = %q, want text/plain", txt.ContentType)
	}
	if bin.ContentType != "application/octet-stream" {
		t.Errorf("binary ContentType = %q, want application/octet-stream", bin.ContentType)
	}
	if !txt.EventDate.Equal(now) {
		t.Errorf("EventDate without a mtime = %v, want the put time %v", txt.EventDate, now)
	}
}

func TestItemsSurviveReopeningAndCountInStatus(t *testing.T) {
	dir, s := newStore(t)
	var ids []string
	for _, c := range []string{"one", "two", ""} {
		it, err := s.Put(strings.NewReader(c), store.PutInput{Name: c + ".txt"})
		if err != nil {
			t.Fatalf("Put: %v", err)
		}
		ids = append(ids, it.ID)
	}
	if ids[0] == ids[1] || ids[1] == ids[2] {
		t.Fatalf("IDs are not distinct: %v", ids)
	}

	s2, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := s2.Status()
	if err != nil || st.Items != 3 {
		t.Fatalf("Status = %+v, %v; want 3 items", st, err)
	}
	if got := content(t, s2, ids[1]); string(got) != "two" {
		t.Errorf("after reopen, Get = %q, want %q", got, "two")
	}
}

func TestRenameKeepsTheIDAndContent(t *testing.T) {
	dir, s := newStore(t)
	data := binaryData()
	it, err := s.Put(bytes.NewReader(data), store.PutInput{Name: "photo.bin"})
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := s.Rename(it.ID, "Holiday photo")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if renamed.ID != it.ID || renamed.Name != "Holiday photo" || len(renamed.Versions) != 1 {
		t.Errorf("unexpected renamed item %+v", renamed)
	}
	s2, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s2.Item(it.ID)
	if err != nil || got.Name != "Holiday photo" {
		t.Errorf("after reopen: %+v, %v; want the new name", got, err)
	}
	if !bytes.Equal(content(t, s2, it.ID), data) {
		t.Error("content changed by rename")
	}
	if st, _ := s2.Status(); st.Items != 1 {
		t.Errorf("Items = %d after a rename, want 1", st.Items)
	}
}

func TestUnknownIDsAreNotFound(t *testing.T) {
	_, s := newStore(t)
	if _, err := s.Put(strings.NewReader("x"), store.PutInput{Name: "x"}); err != nil {
		t.Fatal(err)
	}
	const unknown = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	var buf bytes.Buffer
	if err := s.Get(unknown, &buf); !errors.Is(err, store.ErrNotFound) || buf.Len() != 0 {
		t.Errorf("Get: want ErrNotFound and no output, got %v and %d bytes", err, buf.Len())
	}
	if _, err := s.Item(unknown); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Item: want ErrNotFound, got %v", err)
	}
	if _, err := s.Rename(unknown, "y"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Rename: want ErrNotFound, got %v", err)
	}
}
