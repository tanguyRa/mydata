package store_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/query"
	"github.com/tanguy/mydata/backend/internal/store"
)

// invoiceStore holds three invoices (one paid) and a note.
func invoiceStore(t *testing.T) (dir string, s *store.Store, unpaid, paid, note string) {
	t.Helper()
	dir, s = newStore(t)
	a := put(t, s, "a.txt", "a\n")
	b := put(t, s, "b.txt", "b\n")
	n := put(t, s, "n.txt", "n\n")
	mustTag(t, s, a.ID, "invoice")
	mustTag(t, s, b.ID, "invoice", "paid")
	mustTag(t, s, n.ID, "note")
	return dir, s, a.ID, b.ID, n.ID
}

func mustTag(t *testing.T, s *store.Store, id string, tags ...string) {
	t.Helper()
	if _, err := s.Tag(id, tags); err != nil {
		t.Fatalf("Tag(%s, %q): %v", id, tags, err)
	}
}

func mustSave(t *testing.T, s *store.Store, name, filter string) {
	t.Helper()
	if _, err := s.SaveFilter(name, filter); err != nil {
		t.Fatalf("SaveFilter(%q, %q): %v", name, filter, err)
	}
}

func TestSavedFilterRunsLikeItsFilter(t *testing.T) {
	_, s, unpaid, _, _ := invoiceStore(t)
	f, err := s.SaveFilter("invoices", "tag:invoice -tag:paid")
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.SavedFilter{Name: "invoices", Filter: "tag:invoice -tag:paid"}); f != want {
		t.Errorf("SaveFilter = %+v, want %+v", f, want)
	}
	got := findIDs(t, s, "@invoices")
	if want := findIDs(t, s, "tag:invoice -tag:paid"); !slices.Equal(got, want) || !slices.Equal(got, []string{unpaid}) {
		t.Errorf("@invoices = %q, want %q (= tag:invoice -tag:paid = [%s])", got, want, unpaid)
	}
}

func TestSavedFilterCombinesWithOtherTerms(t *testing.T) {
	_, s, unpaid, paid, note := invoiceStore(t)
	mustSave(t, s, "invoices", "tag:invoice -tag:paid")
	mustSave(t, s, "paid", "tag:paid")
	if got := findIDs(t, s, "@invoices", "tag:nothing"); len(got) != 0 {
		t.Errorf("@invoices tag:nothing = %q, want none", got)
	}
	if got, want := findIDs(t, s, "-@invoices"), sorted(paid, note); !slices.Equal(got, want) {
		t.Errorf("-@invoices = %q, want %q", got, want)
	}
	if got, want := findIDs(t, s, "@invoices or @paid"), sorted(unpaid, paid); !slices.Equal(got, want) {
		t.Errorf("@invoices or @paid = %q, want %q", got, want)
	}
	// A saved filter is one operand: its OR does not leak into the AND.
	mustSave(t, s, "either", "tag:invoice or tag:note")
	if got, want := findIDs(t, s, "@either", "-tag:paid"), sorted(unpaid, note); !slices.Equal(got, want) {
		t.Errorf("@either -tag:paid = %q, want %q", got, want)
	}
}

func TestSavedFilterNarrowedByDate(t *testing.T) {
	_, s, _, _, _ := invoiceStore(t)
	mustSave(t, s, "invoices", "tag:invoice -tag:paid")
	// The fixed clock is in 2026, so every item's event date is in 2026.
	if got := findIDs(t, s, "@invoices", "date:2024"); len(got) != 0 {
		t.Errorf("@invoices date:2024 = %q, want none", got)
	}
	if got, want := findIDs(t, s, "@invoices", "date:2026"), findIDs(t, s, "@invoices"); !slices.Equal(got, want) {
		t.Errorf("@invoices date:2026 = %q, want %q", got, want)
	}
}

func TestSavedFiltersMayReferToOtherSavedFilters(t *testing.T) {
	_, s, unpaid, _, _ := invoiceStore(t)
	mustSave(t, s, "invoices", "tag:invoice")
	mustSave(t, s, "unpaid", "@invoices -tag:paid")
	if got := findIDs(t, s, "@unpaid"); !slices.Equal(got, []string{unpaid}) {
		t.Errorf("@unpaid = %q, want [%s]", got, unpaid)
	}
}

func TestFiltersListsSavedFiltersByName(t *testing.T) {
	dir, s, _, _, _ := invoiceStore(t)
	mustSave(t, s, "invoices", "tag:invoice -tag:paid")
	mustSave(t, s, "b-notes", "tag:note")
	want := []store.SavedFilter{
		{Name: "b-notes", Filter: "tag:note"},
		{Name: "invoices", Filter: "tag:invoice -tag:paid"},
	}
	got, err := s.Filters()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("Filters = %+v, want %+v", got, want)
	}

	// Saved filters persist in the data directory.
	s2, err := store.Open(dir, store.WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s2.Filters(); err != nil || !slices.Equal(got, want) {
		t.Errorf("after reopen Filters = %+v, %v; want %+v", got, err, want)
	}
}

func TestFiltersOfAnEmptyStoreIsEmpty(t *testing.T) {
	_, s := newStore(t)
	got, err := s.Filters()
	if err != nil || len(got) != 0 {
		t.Errorf("Filters = %+v, %v; want none", got, err)
	}
}

func TestSavingAgainReplacesTheFilter(t *testing.T) {
	_, s, _, paid, _ := invoiceStore(t)
	mustSave(t, s, "invoices", "tag:invoice -tag:paid")
	mustSave(t, s, "invoices", "tag:paid")
	got, err := s.Filters()
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.SavedFilter{{Name: "invoices", Filter: "tag:paid"}}; !slices.Equal(got, want) {
		t.Errorf("Filters = %+v, want %+v", got, want)
	}
	if got := findIDs(t, s, "@invoices"); !slices.Equal(got, []string{paid}) {
		t.Errorf("@invoices = %q, want [%s]", got, paid)
	}
}

func TestRemoveFilter(t *testing.T) {
	_, s, _, _, _ := invoiceStore(t)
	mustSave(t, s, "invoices", "tag:invoice -tag:paid")
	f, err := s.RemoveFilter("invoices")
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "invoices" || f.Filter != "tag:invoice -tag:paid" {
		t.Errorf("RemoveFilter = %+v", f)
	}
	if got, err := s.Filters(); err != nil || len(got) != 0 {
		t.Errorf("Filters after rm = %+v, %v; want none", got, err)
	}
	if _, err := s.Query("@invoices"); !errors.Is(err, store.ErrFilterNotFound) {
		t.Errorf("Query(@invoices) after rm: err = %v, want ErrFilterNotFound", err)
	}
	if _, err := s.RemoveFilter("invoices"); !errors.Is(err, store.ErrFilterNotFound) {
		t.Errorf("RemoveFilter twice: err = %v, want ErrFilterNotFound", err)
	}
}

func TestUnknownSavedFilterInAQuery(t *testing.T) {
	_, s := newStore(t)
	if _, err := s.Query("tag:x @nope"); !errors.Is(err, store.ErrFilterNotFound) {
		t.Errorf("Query(@nope): err = %v, want ErrFilterNotFound", err)
	}
}

func TestSaveFilterRejectsBadFilters(t *testing.T) {
	_, s := newStore(t)
	_, err := s.SaveFilter("bad", "tag:(oops")
	var qe *query.Error
	if !errors.As(err, &qe) {
		t.Errorf("SaveFilter(bad filter): err = %v, want a *query.Error", err)
	}
	for _, name := range []string{"", "a b", "@x", "a:b", "a/b", "(x)"} {
		if _, err := s.SaveFilter(name, "tag:x"); !errors.Is(err, store.ErrInvalidFilterName) {
			t.Errorf("SaveFilter(%q): err = %v, want ErrInvalidFilterName", name, err)
		}
	}
	if got, err := s.Filters(); err != nil || len(got) != 0 {
		t.Errorf("Filters = %+v, %v; want none saved", got, err)
	}
}

func TestSaveFilterRejectsCycles(t *testing.T) {
	_, s := newStore(t)
	if _, err := s.SaveFilter("a", "tag:x @a"); err == nil {
		t.Error("SaveFilter(a = @a) succeeded, want an error")
	}
	mustSave(t, s, "a", "tag:x")
	mustSave(t, s, "b", "@a tag:y")
	if _, err := s.SaveFilter("a", "@b"); err == nil {
		t.Error("SaveFilter(a = @b, b = @a) succeeded, want an error")
	}
	if got := findIDs(t, s, "@b"); got == nil {
		t.Error("@b failed after a rejected cycle")
	}
}

func TestSearchResolvesSavedFiltersWithSnippets(t *testing.T) {
	_, s := newStore(t)
	inv := put(t, s, "invoice.txt", "Please find attached the invoice for March.\n")
	put(t, s, "letter.txt", "Dear Alice, thanks for the lovely dinner.\n")
	mustSave(t, s, "inv", "invoice")
	hits := searchHits(t, s, "@inv")
	if got := hitIDs(hits); !slices.Equal(got, []string{inv.ID}) {
		t.Fatalf("Search(@inv) = %q, want [invoice.txt]", got)
	}
	if !strings.Contains(strings.ToLower(hits[0].Snippet), "invoice") {
		t.Errorf("snippet %q does not show the match", hits[0].Snippet)
	}
}
