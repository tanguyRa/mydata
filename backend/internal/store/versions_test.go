package store_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/store"
)

func version(t *testing.T, s *store.Store, id string, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := s.GetVersion(id, n, &buf); err != nil {
		t.Fatalf("GetVersion(%s, %d): %v", id, n, err)
	}
	return buf.Bytes()
}

func TestPutVersionAddsAVersionKeepingTheID(t *testing.T) {
	_, s := newStore(t)
	it, err := s.Put(strings.NewReader("milk\neggs\n"), store.PutInput{Name: "list.txt"})
	if err != nil {
		t.Fatal(err)
	}
	got, added, err := s.PutVersion(it.ID, strings.NewReader("milk\nbutter\n"))
	if err != nil {
		t.Fatalf("PutVersion: %v", err)
	}
	if !added || got.ID != it.ID || len(got.Versions) != 2 || got.Current().Size != 12 || got.Name != "list.txt" {
		t.Errorf("PutVersion = %+v, added %v; want 2 versions of %s", got, added, it.ID)
	}
	if c := content(t, s, it.ID); string(c) != "milk\nbutter\n" {
		t.Errorf("Get = %q, want the new version", c)
	}
	if c := version(t, s, it.ID, 1); string(c) != "milk\neggs\n" {
		t.Errorf("GetVersion 1 = %q, want the first version", c)
	}
	if c := version(t, s, it.ID, 2); string(c) != "milk\nbutter\n" {
		t.Errorf("GetVersion 2 = %q, want the second version", c)
	}
	st, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.Items != 1 || st.LogicalBytes != 12 {
		t.Errorf("Status = %+v, want 1 item of 12 logical bytes", st)
	}
}

func TestPutVersionStampsTheVersionWithTheClock(t *testing.T) {
	dir, s := newStore(t)
	it, err := s.Put(strings.NewReader("a"), store.PutInput{Name: "a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(48 * time.Hour)
	s2, err := store.Open(dir, store.WithClock(func() time.Time { return later }))
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := s2.PutVersion(it.ID, strings.NewReader("b"))
	if err != nil {
		t.Fatalf("PutVersion: %v", err)
	}
	if len(got.Versions) != 2 {
		t.Fatalf("got %d versions, want 2", len(got.Versions))
	}
	if !got.Versions[0].Created.Equal(now) || !got.Versions[1].Created.Equal(later) {
		t.Errorf("version times = %v, %v; want %v, %v", got.Versions[0].Created, got.Versions[1].Created, now, later)
	}
	if !got.Created.Equal(now) {
		t.Errorf("item Created = %v, want the first put's %v", got.Created, now)
	}
}

func TestPutVersionOfIdenticalContentIsANoOp(t *testing.T) {
	_, s := newStore(t)
	it, err := s.Put(strings.NewReader("same"), store.PutInput{Name: "s.txt"})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	got, added, err := s.PutVersion(it.ID, strings.NewReader("same"))
	if err != nil {
		t.Fatalf("PutVersion: %v", err)
	}
	if added || got.ID != it.ID || len(got.Versions) != 1 {
		t.Errorf("PutVersion of the same bytes = %+v, added %v; want 1 version, not added", got, added)
	}
	after, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if after.StoredBytes != before.StoredBytes || after.Chunks != before.Chunks || after.BytesUsed != before.BytesUsed {
		t.Errorf("a no-op version changed the store: before %+v, after %+v", before, after)
	}

	// Reverting to an older version's content is a real change.
	if _, _, err := s.PutVersion(it.ID, strings.NewReader("other")); err != nil {
		t.Fatal(err)
	}
	got, added, err = s.PutVersion(it.ID, strings.NewReader("same"))
	if err != nil {
		t.Fatal(err)
	}
	if !added || len(got.Versions) != 3 {
		t.Errorf("reverting: added %v, %d versions; want added, 3 versions", added, len(got.Versions))
	}
}

func TestPutVersionOfAnUnknownItem(t *testing.T) {
	_, s := newStore(t)
	_, _, err := s.PutVersion("01ARZ3NDEKTSV4RRFFQ69G5FAV", strings.NewReader("x"))
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("PutVersion of an unknown item: err = %v, want ErrNotFound", err)
	}
	st, _ := s.Status()
	if st.Items != 0 || st.Chunks != 0 {
		t.Errorf("a failed PutVersion stored something: %+v", st)
	}
}

func TestGetVersionErrors(t *testing.T) {
	_, s := newStore(t)
	it, err := s.Put(strings.NewReader("x"), store.PutInput{Name: "x.txt"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, -1, 2, 9} {
		var buf bytes.Buffer
		err := s.GetVersion(it.ID, n, &buf)
		if !errors.Is(err, store.ErrVersionNotFound) {
			t.Errorf("GetVersion(%d): err = %v, want ErrVersionNotFound", n, err)
		}
		if buf.Len() != 0 {
			t.Errorf("GetVersion(%d) wrote %d bytes", n, buf.Len())
		}
	}
	if err := s.GetVersion("01ARZ3NDEKTSV4RRFFQ69G5FAV", 1, &bytes.Buffer{}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetVersion of an unknown item: err = %v, want ErrNotFound", err)
	}
}

func TestANewVersionKeepsTheItemsTags(t *testing.T) {
	_, s := newStore(t)
	it := put(t, s, "notes.md", "v1\n")
	if _, err := s.Tag(it.ID, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	if got := findIDs(t, s, "tag:work", "ext:md"); !slices.Equal(got, []string{it.ID}) {
		t.Fatalf("Find before the new version = %v", got)
	}
	got, added, err := s.PutVersion(it.ID, strings.NewReader("v2\n"))
	if err != nil || !added {
		t.Fatalf("PutVersion: added %v, %v", added, err)
	}
	if !slices.Equal(got.Tags, []string{"work"}) || !slices.Equal(got.SystemTags, it.SystemTags) {
		t.Errorf("after PutVersion tags = %v, system tags = %v; want [work] and %v", got.Tags, got.SystemTags, it.SystemTags)
	}
	if got := findIDs(t, s, "tag:work", "ext:md"); !slices.Equal(got, []string{it.ID}) {
		t.Errorf("Find after the new version = %v, want [%s]", got, it.ID)
	}
}
