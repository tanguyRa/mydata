package index_test

import (
	"reflect"
	"testing"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
)

// fakeTexts serves each item's text from a map, keyed by the text itself,
// and counts the texts read.
type fakeTexts struct {
	text  map[string]string
	reads []string
}

func (f *fakeTexts) Key(it item.Item) string {
	if f.text[it.ID] == "" {
		return ""
	}
	return "k:" + f.text[it.ID]
}

func (f *fakeTexts) Text(it item.Item) (string, error) {
	f.reads = append(f.reads, it.ID)
	return f.text[it.ID], nil
}

var syncQueries = [][]string{{"invoice"}, {"receipt"}, {"tag:work"}, {"ext:txt"}, {"links-to:B"}, {"-invoice"}}

func syncResults(t *testing.T, ix *index.Index) [][]index.Hit {
	t.Helper()
	var out [][]index.Hit
	for _, q := range syncQueries {
		out = append(out, search(t, ix, q...))
	}
	return out
}

func TestSyncOnlyRederivesChangedItems(t *testing.T) {
	ix, err := index.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	a, b, c, d := it("A", []string{"work"}, txt), it("B", nil, txt), it("C", nil, txt), it("D", nil, txt)
	texts := &fakeTexts{text: map[string]string{"A": "invoice one", "B": "invoice two", "C": "receipt", "D": ""}}
	if err := ix.Sync([]item.Item{a, b, c, d}, "p1", texts); err != nil {
		t.Fatal(err)
	}
	if !sameIDs(texts.reads, []string{"A", "B", "C"}) {
		t.Errorf("first Sync read %q, want every item with text", texts.reads)
	}

	// A renamed and retagged (text unchanged), B's content changed, C
	// removed, D unchanged, E new, A links to B.
	texts.reads = nil
	a.Name, a.Tags = "renamed", []string{"home"}
	a.LinksOut = []item.Link{{From: "A", To: "B", Type: "attachment-of"}}
	texts.text["B"] = "receipt two"
	e := it("E", []string{"work"}, txt)
	texts.text["E"] = "invoice three"
	delete(texts.text, "C")
	items := []item.Item{a, b, d, e}
	if err := ix.Sync(items, "p2", texts); err != nil {
		t.Fatal(err)
	}
	if !sameIDs(texts.reads, []string{"B", "E"}) {
		t.Errorf("second Sync read %q, want only the changed and new items [B E]", texts.reads)
	}
	if pos, err := ix.Position(); err != nil || pos != "p2" {
		t.Errorf("Position = %q, %v; want p2", pos, err)
	}

	full, err := index.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	if err := full.Sync(items, "p2", &fakeTexts{text: texts.text}); err != nil {
		t.Fatal(err)
	}
	if got, want := syncResults(t, ix), syncResults(t, full); !reflect.DeepEqual(got, want) {
		t.Errorf("incremental results differ from a full rebuild:\ngot  %+v\nwant %+v", got, want)
	}
	if got := hitIDs(search(t, ix, "invoice")); !sameIDs(got, []string{"A", "E"}) {
		t.Errorf("Search(invoice) = %q, want [A E]", got)
	}

	texts.reads = nil
	if err := ix.Sync(items, "p3", texts); err != nil {
		t.Fatal(err)
	}
	if len(texts.reads) != 0 {
		t.Errorf("Sync of unchanged items read %q", texts.reads)
	}
}

func TestSyncAfterReplaceDocsRederivesEverything(t *testing.T) {
	// ReplaceDocs records no text keys: a stale text must not survive.
	ix := openDocs(t, doc("A", "invoice"))
	texts := &fakeTexts{text: map[string]string{"A": "receipt"}}
	if err := ix.Sync([]item.Item{it("A", nil, txt)}, "p2", texts); err != nil {
		t.Fatal(err)
	}
	if got := hitIDs(search(t, ix, "invoice")); len(got) != 0 {
		t.Errorf("Search(invoice) = %q, want nothing", got)
	}
	if got := hitIDs(search(t, ix, "receipt")); !sameIDs(got, []string{"A"}) {
		t.Errorf("Search(receipt) = %q, want [A]", got)
	}
}
