package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/extract"
	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/store"
)

// searchHits runs the terms joined with spaces as one filter (as find does).
func searchHits(t *testing.T, s *store.Store, terms ...string) []store.Hit {
	t.Helper()
	hits, err := s.Search(strings.Join(terms, " "))
	if err != nil {
		t.Fatalf("Search(%q): %v", terms, err)
	}
	return hits
}

func hitIDs(hits []store.Hit) []string {
	out := []string{}
	for _, h := range hits {
		out = append(out, h.Item.ID)
	}
	return out
}

func TestSearchFindsTextItemsByContent(t *testing.T) {
	_, s := newStore(t)
	inv := put(t, s, "invoice.txt", "Please find attached the invoice for March.\n")
	put(t, s, "letter.txt", "Dear Alice, thanks for the lovely dinner.\n")
	hits := searchHits(t, s, "invoice")
	if got := hitIDs(hits); !slices.Equal(got, []string{inv.ID}) {
		t.Fatalf("Search(invoice) = %q, want [invoice.txt]", got)
	}
	if hits[0].Item.Name != "invoice.txt" {
		t.Errorf("hit item = %+v, want the full invoice.txt item", hits[0].Item)
	}
	if !strings.Contains(strings.ToLower(hits[0].Snippet), "invoice") {
		t.Errorf("snippet %q does not show the match", hits[0].Snippet)
	}
	if got := findIDs(t, s, "invoice"); !slices.Equal(got, []string{inv.ID}) {
		t.Errorf("Find(invoice) = %q, want [invoice.txt] like Search", got)
	}
}

func TestSearchCombinesTextAndTags(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "invoice 42 for client acme\n")
	b := put(t, s, "b.txt", "invoice 17, paid in full\n")
	put(t, s, "c.txt", "invoice for the plumber\n")
	for _, x := range []string{a.ID, b.ID} {
		if _, err := s.Tag(x, []string{"work"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := hitIDs(searchHits(t, s, "invoice", "tag:work")); !slices.Equal(got, sorted(a.ID, b.ID)) {
		t.Errorf("Search(invoice tag:work) = %q, want [a b]", got)
	}
}

func TestSearchSeesNewItems(t *testing.T) {
	_, s := newStore(t)
	if got := hitIDs(searchHits(t, s, "invoice")); len(got) != 0 {
		t.Fatalf("Search(invoice) on an empty store = %q", got)
	}
	inv := put(t, s, "invoice.txt", "an invoice\n")
	if got := hitIDs(searchHits(t, s, "invoice")); !slices.Equal(got, []string{inv.ID}) {
		t.Errorf("after put, Search(invoice) = %q, want [invoice.txt]", got)
	}
}

func TestBinaryItemsAreNotTextIndexed(t *testing.T) {
	_, s := newStore(t)
	txt := put(t, s, "invoice.txt", "the invoice\n")
	put(t, s, "blob.bin", "\x00\x01\x02 the invoice \x00\xff")
	put(t, s, "image.png", "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR invoice")
	if got := hitIDs(searchHits(t, s, "invoice")); !slices.Equal(got, []string{txt.ID}) {
		t.Errorf("Search(invoice) = %q, want only the txt item", got)
	}
}

func TestItemsOverTheSizeCapAreNotTextIndexed(t *testing.T) {
	_, s := newStore(t)
	body := func(n int) string {
		head := "invoice "
		return head + strings.Repeat("x", n-len(head))
	}
	at := put(t, s, "at.txt", body(extract.MaxSize))
	put(t, s, "over.txt", body(extract.MaxSize+1))
	if got := hitIDs(searchHits(t, s, "invoice")); !slices.Equal(got, []string{at.ID}) {
		t.Errorf("Search(invoice) = %q, want only the item of exactly MaxSize bytes", got)
	}
	if got := findIDs(t, s, "ext:txt"); len(got) != 2 {
		t.Errorf("Find(ext:txt) = %q, want both items (metadata is still indexed)", got)
	}
}

func TestLatin1TextIsSearchable(t *testing.T) {
	_, s := newStore(t)
	it := put(t, s, "menu.txt", "caf\xe9 cr\xe8me\n")
	if got := hitIDs(searchHits(t, s, "crème")); !slices.Equal(got, []string{it.ID}) {
		t.Errorf("Search(crème) = %q, want [menu.txt]", got)
	}
}

// fixtureStore puts a mixed set of items and tags.
func fixtureStore(t *testing.T) (string, *store.Store) {
	t.Helper()
	dir, s := newStore(t)
	a := put(t, s, "a.txt", "invoice 42 for client acme\n")
	b := put(t, s, "b.txt", "invoice 17, paid in full\n")
	put(t, s, "c.txt", "The quarterly report is due.\n")
	put(t, s, "d.bin", "\x00invoice\x00")
	if _, err := s.Tag(a.ID, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Tag(b.ID, []string{"work", "paid"}); err != nil {
		t.Fatal(err)
	}
	return dir, s
}

var queries = [][]string{{"invoice"}, {`"quarterly report"`}, {"invoice", "tag:work"}, {"tag:paid"}, {"ext:bin"}}

func allResults(t *testing.T, s *store.Store) [][]store.Hit {
	t.Helper()
	var out [][]store.Hit
	for _, q := range queries {
		out = append(out, searchHits(t, s, q...))
	}
	return out
}

func TestReindexAfterDeletingTheIndexGivesTheSameResults(t *testing.T) {
	dir, s := fixtureStore(t)
	before := allResults(t, s)
	if len(before[0]) != 2 {
		t.Fatalf("Search(invoice) = %q before reindex, want the two txt invoices", hitIDs(before[0]))
	}
	if err := os.RemoveAll(filepath.Join(dir, "index")); err != nil {
		t.Fatal(err)
	}
	stats, err := s.Reindex()
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if want := (store.ReindexStats{Items: 4, TextIndexed: 3}); stats != want {
		t.Errorf("Reindex = %+v, want %+v", stats, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "index")); err != nil {
		t.Errorf("Reindex left no index: %v", err)
	}
	if after := allResults(t, s); !reflect.DeepEqual(before, after) {
		t.Errorf("results changed across reindex:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestReindexRebuildsAnIndexThatLooksUpToDate(t *testing.T) {
	dir, s := fixtureStore(t)
	before := allResults(t, s)
	// Empty the index behind the store's back, keeping the log position it
	// records: the store has no reason to notice, Reindex must not care.
	ix, err := index.Open(filepath.Join(dir, "index"))
	if err != nil {
		t.Fatal(err)
	}
	pos, err := ix.Position()
	if err != nil || pos == "" {
		t.Fatalf("Position = %q, %v", pos, err)
	}
	if err := ix.ReplaceDocs(nil, pos); err != nil {
		t.Fatal(err)
	}
	ix.Close()
	if got := hitIDs(searchHits(t, s, "invoice")); len(got) != 0 {
		t.Fatalf("emptied index still finds %q; the test cannot tell a rebuild", got)
	}
	if _, err := s.Reindex(); err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if after := allResults(t, s); !reflect.DeepEqual(before, after) {
		t.Errorf("results after Reindex differ:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestReindexOfAnEmptyStore(t *testing.T) {
	_, s := newStore(t)
	stats, err := s.Reindex()
	if err != nil || stats != (store.ReindexStats{}) {
		t.Errorf("Reindex = %+v, %v; want zero stats", stats, err)
	}
}

func TestIndexUpdateOnlyExtractsChangedItems(t *testing.T) {
	dir, s := fixtureStore(t)
	extracted := store.CountExtractions(t)
	allResults(t, s)
	if *extracted != 3 {
		t.Fatalf("first find extracted %d items, want the 3 text items", *extracted)
	}

	*extracted = 0
	e := put(t, s, "e.txt", "another invoice\n")
	searchHits(t, s, "invoice")
	if *extracted != 1 {
		t.Errorf("find after one put extracted %d items, want 1", *extracted)
	}

	*extracted = 0
	if _, err := s.Tag(e.ID, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rename(e.ID, "e2.txt"); err != nil {
		t.Fatal(err)
	}
	searchHits(t, s, "invoice")
	if *extracted != 0 {
		t.Errorf("find after tag and rename extracted %d items, want 0", *extracted)
	}

	*extracted = 0
	if _, _, err := s.PutVersion(e.ID, strings.NewReader("a receipt now\n")); err != nil {
		t.Fatal(err)
	}
	incremental := allResults(t, s)
	if *extracted != 1 {
		t.Errorf("find after a new version extracted %d items, want 1", *extracted)
	}
	if got := hitIDs(searchHits(t, s, "receipt")); !slices.Equal(got, []string{e.ID}) {
		t.Errorf("Search(receipt) = %q, want the new version's item", got)
	}

	if err := os.RemoveAll(filepath.Join(dir, "index")); err != nil {
		t.Fatal(err)
	}
	if full := allResults(t, s); !reflect.DeepEqual(incremental, full) {
		t.Errorf("incremental results differ from a full rebuild:\nincremental %+v\nfull        %+v", incremental, full)
	}
}
