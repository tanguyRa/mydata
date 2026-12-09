package store_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/query"
	"github.com/tanguy/mydata/backend/internal/store"
)

var may2019 = time.Date(2019, 5, 1, 12, 0, 0, 0, time.UTC)

func putAt(t *testing.T, s *store.Store, name string, mtime time.Time) item.Item {
	t.Helper()
	it, err := s.Put(strings.NewReader(name+"\n"), store.PutInput{Name: name, ModTime: mtime})
	if err != nil {
		t.Fatalf("Put(%s): %v", name, err)
	}
	return it
}

func queryIDs(t *testing.T, s *store.Store, filter string) []string {
	t.Helper()
	items, err := s.Query(filter)
	if err != nil {
		t.Fatalf("Query(%q): %v", filter, err)
	}
	return ids(items)
}

func checkEventDate(t *testing.T, it item.Item, want time.Time, source string) {
	t.Helper()
	if !it.EventDate.Equal(want) || it.EventDateSource != source {
		t.Errorf("%s event date = %v (%s), want %v (%s)", it.ID, it.EventDate, it.EventDateSource, want, source)
	}
}

func TestPutRecordsWhereTheEventDateComesFrom(t *testing.T) {
	_, s := newStore(t)
	checkEventDate(t, putAt(t, s, "old.txt", may2019), may2019, item.DateSourceMtime)
	checkEventDate(t, putAt(t, s, "piped.txt", time.Time{}), now, item.DateSourceIngested)
}

func TestSetDateThenClear(t *testing.T) {
	dir, s := newStore(t)
	a := putAt(t, s, "a.txt", may2019)
	feb := time.Date(2021, 2, 3, 0, 0, 0, 0, time.UTC)

	it, err := s.SetDate(a.ID, feb)
	if err != nil {
		t.Fatal(err)
	}
	checkEventDate(t, it, feb, item.DateSourceOverride)
	if got := queryIDs(t, s, "date:2021-02"); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("after set-date Query(date:2021-02) = %q, want [a]", got)
	}
	if got := queryIDs(t, s, "date:2019"); len(got) != 0 {
		t.Errorf("after set-date Query(date:2019) = %q, want none", got)
	}

	// The override survives reopening the store.
	s2, err := store.Open(dir, store.WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	it, err = s2.Item(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkEventDate(t, it, feb, item.DateSourceOverride)

	it, err = s2.ClearDate(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkEventDate(t, it, may2019, item.DateSourceMtime)
	if got := queryIDs(t, s2, "date:2019"); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("after clear Query(date:2019) = %q, want [a]", got)
	}
}

func TestSetDateOfAnUnknownItemIsNotFound(t *testing.T) {
	_, s := newStore(t)
	if _, err := s.SetDate("01HZZZZZZZZZZZZZZZZZZZZZZZ", may2019); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SetDate(unknown) err = %v, want ErrNotFound", err)
	}
	if _, err := s.ClearDate("01HZZZZZZZZZZZZZZZZZZZZZZZ"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("ClearDate(unknown) err = %v, want ErrNotFound", err)
	}
}

func TestQueryCombinesTagsTypesAndDates(t *testing.T) {
	_, s := newStore(t)
	inv, err := s.Put(strings.NewReader("%PDF-1.4\n"), store.PutInput{Name: "invoice.pdf", ModTime: time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	paid, err := s.Put(strings.NewReader("%PDF-1.4\n%paid\n"), store.PutInput{Name: "paid.pdf", ModTime: time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	note := putAt(t, s, "note.md", time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC))
	for id, tags := range map[string][]string{inv.ID: {"x"}, paid.ID: {"x", "paid"}, note.ID: {"x"}} {
		if _, err := s.Tag(id, tags); err != nil {
			t.Fatal(err)
		}
	}
	if got := queryIDs(t, s, "tag:x type:pdf -tag:paid date:>2024-03"); !slices.Equal(got, []string{inv.ID}) {
		t.Errorf("PRD example = %q, want [invoice]", got)
	}
	if got := queryIDs(t, s, "type:pdf or ext:md"); !slices.Equal(got, sorted(inv.ID, paid.ID, note.ID)) {
		t.Errorf("type:pdf or ext:md = %q, want all three by ID", got)
	}
	items, err := s.Query("tag:paid")
	if err != nil || len(items) != 1 || items[0].Name != "paid.pdf" || !slices.Equal(items[0].Tags, []string{"paid", "x"}) {
		t.Errorf("Query(tag:paid) = %+v, %v; want the paid item with its tags", items, err)
	}
}

func TestQueryErrors(t *testing.T) {
	_, s := newStore(t)
	putAt(t, s, "a.txt", may2019)
	_, err := s.Query("tag:(oops")
	var qe *query.Error
	if !errors.As(err, &qe) || qe.Pos != 4 {
		t.Errorf("Query(tag:(oops) err = %v, want a *query.Error at 4", err)
	}
	if _, err := s.Query("tag:a tag:/"); !errors.Is(err, index.ErrInvalidTerm) && !errors.As(err, &qe) {
		t.Errorf("Query with an invalid tag err = %v, want ErrInvalidTerm or a *query.Error", err)
	}
}
