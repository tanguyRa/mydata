package index_test

import (
	"errors"
	"testing"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
)

// linked gives each item its outgoing links, as the item model does
// (the index derives links from LinksOut).
func linked(items []item.Item, links ...item.Link) []item.Item {
	for i := range items {
		for _, l := range links {
			if l.From == items[i].ID {
				items[i].LinksOut = append(items[i].LinksOut, l)
			}
			if l.To == items[i].ID {
				items[i].LinksIn = append(items[i].LinksIn, l)
			}
		}
	}
	return items
}

func TestFindLinkTerms(t *testing.T) {
	// A -references-> B, A -attachment-of-> C, C -references-> B, D alone.
	ix := open(t, linked(
		[]item.Item{it("A", nil, md), it("B", nil, md), it("C", []string{"work"}, pdf), it("D", nil, md)},
		item.Link{From: "A", To: "B", Type: item.LinkReferences},
		item.Link{From: "A", To: "C", Type: item.LinkAttachmentOf},
		item.Link{From: "C", To: "B", Type: item.LinkReferences},
	)...)
	cases := []struct {
		terms []string
		want  []string
	}{
		{[]string{"linked:B"}, []string{"A", "C"}},
		{[]string{"links-to:B"}, []string{"A", "C"}},
		{[]string{"linked-from:B"}, nil},
		{[]string{"linked:A"}, []string{"B", "C"}},
		{[]string{"links-to:A"}, nil},
		{[]string{"linked-from:A"}, []string{"B", "C"}},
		{[]string{"linked:C"}, []string{"A", "B"}},
		{[]string{"links-to:C"}, []string{"A"}},
		{[]string{"linked-from:C"}, []string{"B"}},
		{[]string{"linked:D"}, nil},
		{[]string{"linked:UNKNOWN"}, nil},
		// typed: <id>/<type>
		{[]string{"linked:A/attachment-of"}, []string{"C"}},
		{[]string{"linked:A/references"}, []string{"B"}},
		{[]string{"linked:A/reply-to"}, nil},
		{[]string{"links-to:C/attachment-of"}, []string{"A"}},
		{[]string{"links-to:C/references"}, nil},
		{[]string{"linked-from:A/references"}, []string{"B"}},
		{[]string{"links-to:B/references"}, []string{"A", "C"}},
		// ANDed with tag terms
		{[]string{"linked:B", "tag:work"}, []string{"C"}},
		{[]string{"links-to:B", "ext:md"}, []string{"A"}},
	}
	for _, c := range cases {
		if got := find(t, ix, c.terms...); !sameIDs(got, c.want) {
			t.Errorf("Find(%q) = %q, want %q", c.terms, got, c.want)
		}
	}
}

func TestReplaceDropsLinksItNoLongerHolds(t *testing.T) {
	ab := item.Link{From: "A", To: "B", Type: item.LinkReferences}
	ix := open(t, linked([]item.Item{it("A", nil, md), it("B", nil, md)}, ab)...)
	if got := find(t, ix, "linked:B"); !sameIDs(got, []string{"A"}) {
		t.Fatalf("Find(linked:B) = %q, want [A]", got)
	}
	if err := ix.Replace([]item.Item{it("A", nil, md), it("B", nil, md)}); err != nil {
		t.Fatal(err)
	}
	if got := find(t, ix, "linked:B"); len(got) != 0 {
		t.Errorf("after Replace without the link, Find(linked:B) = %q, want nothing", got)
	}
}

func TestFindRejectsInvalidLinkTerms(t *testing.T) {
	ix := open(t, it("A", nil, md))
	for _, term := range []string{"linked:", "links-to:", "linked-from:", "linked:/references", "linked:A/"} {
		if ids, err := ix.Find([]string{term}); !errors.Is(err, index.ErrInvalidTerm) {
			t.Errorf("Find(%q) = %q, %v; want ErrInvalidTerm", term, ids, err)
		}
	}
}

// Link terms are filter terms like any other: they combine with or,
// negation and groups.
func TestQueryLinkTermsInGroupsAndNegation(t *testing.T) {
	ix := open(t, linked(
		[]item.Item{it("A", nil, md), it("B", nil, md), it("C", []string{"work"}, pdf), it("D", nil, md)},
		item.Link{From: "A", To: "B", Type: item.LinkReferences},
		item.Link{From: "A", To: "C", Type: item.LinkAttachmentOf},
		item.Link{From: "C", To: "B", Type: item.LinkReferences},
	)...)
	cases := []struct {
		filter string
		want   []string
	}{
		{"-linked:B", []string{"B", "D"}},
		{"links-to:C or linked-from:C", []string{"A", "B"}},
		{"(links-to:B or tag:work) -type:pdf", []string{"A"}},
		{"-(linked:A/attachment-of or linked:B)", []string{"B", "D"}},
		{`linked:"A/references"`, []string{"B"}},
	}
	for _, c := range cases {
		if got := runQuery(t, ix, c.filter); !sameIDs(got, c.want) {
			t.Errorf("Query(%q) = %q, want %q", c.filter, got, c.want)
		}
	}
}
