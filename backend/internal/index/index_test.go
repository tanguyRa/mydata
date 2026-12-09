package index_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
)

func it(id string, tags, system []string) item.Item {
	return item.Item{ID: id, Name: id + ".name", Tags: tags, SystemTags: system}
}

var md = []string{"ext:md", "source:cli", "type:markdown"}
var pdf = []string{"ext:pdf", "source:cli", "type:pdf"}

// open opens an index in a fresh directory holding items.
func open(t *testing.T, items ...item.Item) *index.Index {
	t.Helper()
	ix, err := index.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { ix.Close() })
	if err := ix.Replace(items); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	return ix
}

func find(t *testing.T, ix *index.Index, terms ...string) []string {
	t.Helper()
	ids, err := ix.Find(terms)
	if err != nil {
		t.Fatalf("Find(%q): %v", terms, err)
	}
	return ids
}

func sameIDs(got, want []string) bool {
	return len(got) == len(want) && (len(got) == 0 || slices.Equal(got, want))
}

func TestFindTerms(t *testing.T) {
	ix := open(t,
		it("A", []string{"work/clientA"}, md),
		it("B", []string{"work"}, pdf),
		it("C", []string{"workshop", "client:acme"}, md),
		it("D", []string{"client:acmecorp", "home/work"}, pdf),
		it("E", nil, nil),
	)
	cases := []struct {
		terms []string
		want  []string
	}{
		{[]string{"tag:work"}, []string{"A", "B"}},
		{[]string{"tag:work/clientA"}, []string{"A"}},
		{[]string{"tag:work/clientB"}, nil},
		{[]string{"tag:wor"}, nil},
		{[]string{"tag:work/client"}, nil},
		{[]string{"tag:workshop"}, []string{"C"}},
		{[]string{"tag:home"}, []string{"D"}},
		{[]string{"client:acme"}, []string{"C"}},
		{[]string{"client:other"}, nil},
		{[]string{"client:acm"}, nil},
		{[]string{"type:markdown"}, []string{"A", "C"}},
		{[]string{"ext:pdf"}, []string{"B", "D"}},
		{[]string{"source:cli"}, []string{"A", "B", "C", "D"}},
		{[]string{"tag:work", "ext:md"}, []string{"A"}},
		{[]string{"ext:md", "tag:work"}, []string{"A"}},
		{[]string{"type:markdown", "client:acme", "tag:workshop"}, []string{"C"}},
		{[]string{"tag:work", "client:acme"}, nil},
	}
	for _, c := range cases {
		if got := find(t, ix, c.terms...); !sameIDs(got, c.want) {
			t.Errorf("Find(%q) = %q, want %q", c.terms, got, c.want)
		}
	}
}

func TestFindTreatsTagsLiterally(t *testing.T) {
	ix := open(t,
		it("A", []string{"a_c", "100%", "o'brien/x"}, nil),
		it("B", []string{"abc", "1000", "WORK"}, nil),
	)
	cases := []struct {
		term string
		want []string
	}{
		{"tag:a_c", []string{"A"}},
		{"tag:a%", nil},
		{"tag:100%", []string{"A"}},
		{"tag:o'brien", []string{"A"}},
		{"tag:abc", []string{"B"}},
		{"tag:WORK", []string{"B"}},
	}
	for _, c := range cases {
		if got := find(t, ix, c.term); !sameIDs(got, c.want) {
			t.Errorf("Find(%q) = %q, want %q", c.term, got, c.want)
		}
	}
}

func TestFindRejectsInvalidTerms(t *testing.T) {
	ix := open(t, it("A", []string{"work"}, md))
	// A bare word is a full-text term since M1-07, not an invalid tag term.
	for _, term := range []string{"tag:", ":x", "client:", ""} {
		if ids, err := ix.Find([]string{term}); !errors.Is(err, index.ErrInvalidTerm) {
			t.Errorf("Find(%q) = %q, %v; want ErrInvalidTerm", term, ids, err)
		}
	}
}

func TestReplaceDropsWhatItNoLongerHolds(t *testing.T) {
	ix := open(t, it("A", []string{"work"}, md), it("B", []string{"work"}, md))
	if err := ix.Replace([]item.Item{it("A", []string{"home"}, md)}); err != nil {
		t.Fatal(err)
	}
	if got := find(t, ix, "tag:work"); len(got) != 0 {
		t.Errorf("Find(tag:work) = %q, want nothing", got)
	}
	if got := find(t, ix, "tag:home"); !sameIDs(got, []string{"A"}) {
		t.Errorf("Find(tag:home) = %q, want [A]", got)
	}
	if got := find(t, ix, "source:cli"); !sameIDs(got, []string{"A"}) {
		t.Errorf("Find(source:cli) = %q, want [A]", got)
	}
}

func TestIndexPersistsAcrossOpens(t *testing.T) {
	dir := t.TempDir()
	ix, err := index.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := ix.Replace([]item.Item{it("A", []string{"work"}, md)}); err != nil {
		t.Fatal(err)
	}
	if err := ix.Close(); err != nil {
		t.Fatal(err)
	}
	ix, err = index.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	if got := find(t, ix, "tag:work"); !sameIDs(got, []string{"A"}) {
		t.Errorf("after reopen Find(tag:work) = %q, want [A]", got)
	}
}

func TestAnEmptyIndexFindsNothing(t *testing.T) {
	ix := open(t)
	if got := find(t, ix, "tag:work"); len(got) != 0 {
		t.Errorf("Find = %q, want nothing", got)
	}
	tags, err := ix.Tags()
	if err != nil || len(tags) != 0 {
		t.Errorf("Tags = %v, %v; want none", tags, err)
	}
}

func TestTagsCountsItemsPerTag(t *testing.T) {
	ix := open(t,
		it("A", []string{"work/clientA", "home"}, md),
		it("B", []string{"home"}, md),
		it("C", nil, pdf),
	)
	got, err := ix.Tags()
	if err != nil {
		t.Fatal(err)
	}
	want := []index.TagCount{
		{Tag: "ext:md", Count: 2, System: true},
		{Tag: "ext:pdf", Count: 1, System: true},
		{Tag: "home", Count: 2},
		{Tag: "source:cli", Count: 3, System: true},
		{Tag: "type:markdown", Count: 2, System: true},
		{Tag: "type:pdf", Count: 1, System: true},
		{Tag: "work/clientA", Count: 1},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Tags =\n%+v\nwant\n%+v", got, want)
	}
}
