package index_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/query"
)

var txt = []string{"ext:txt", "source:cli", "type:text"}

func doc(id, text string, tags ...string) index.Doc {
	return index.Doc{Item: it(id, tags, txt), Text: text}
}

// openDocs opens an index in a fresh directory holding docs.
func openDocs(t *testing.T, docs ...index.Doc) *index.Index {
	t.Helper()
	ix, err := index.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { ix.Close() })
	if err := ix.ReplaceDocs(docs, "p1"); err != nil {
		t.Fatalf("ReplaceDocs: %v", err)
	}
	return ix
}

// search runs the terms joined with spaces as one filter (as find does).
func search(t *testing.T, ix *index.Index, terms ...string) []index.Hit {
	t.Helper()
	filter := strings.Join(terms, " ")
	e, err := query.Parse(filter)
	if err != nil {
		t.Fatalf("Parse(%q): %v", filter, err)
	}
	hits, err := ix.Search(e)
	if err != nil {
		t.Fatalf("Search(%q): %v", filter, err)
	}
	return hits
}

func hitIDs(hits []index.Hit) []string {
	var ids []string
	for _, h := range hits {
		ids = append(ids, h.ID)
	}
	return ids
}

func TestABareWordMatchesTheText(t *testing.T) {
	ix := openDocs(t,
		doc("A", "Please find attached the invoice for March."),
		doc("B", "Thanks for the lovely dinner."),
	)
	hits := search(t, ix, "invoice")
	if got := hitIDs(hits); !sameIDs(got, []string{"A"}) {
		t.Fatalf("Search(invoice) = %q, want [A]", got)
	}
	if !strings.Contains(strings.ToLower(hits[0].Snippet), "invoice") {
		t.Errorf("snippet %q does not show the match", hits[0].Snippet)
	}
	if got := find(t, ix, "invoice"); !sameIDs(got, []string{"A"}) {
		t.Errorf("Find(invoice) = %q, want [A] like Search", got)
	}
	if got := hitIDs(search(t, ix, "dinner")); !sameIDs(got, []string{"B"}) {
		t.Errorf("Search(dinner) = %q, want [B]", got)
	}
	if got := hitIDs(search(t, ix, "nowhere")); len(got) != 0 {
		t.Errorf("Search(nowhere) = %q, want nothing", got)
	}
}

func TestTextMatchingIgnoresCase(t *testing.T) {
	ix := openDocs(t, doc("A", "The INVOICE from Zoë"), doc("B", "nothing"))
	for _, term := range []string{"invoice", "Invoice", "zoë", "ZOË"} {
		if got := hitIDs(search(t, ix, term)); !sameIDs(got, []string{"A"}) {
			t.Errorf("Search(%q) = %q, want [A]", term, got)
		}
	}
}

func TestSeveralWordsMatchAnywhereInTheText(t *testing.T) {
	ix := openDocs(t,
		doc("A", "The quarterly report is due on Friday."),
		doc("B", "This report covers the quarterly planning meeting."),
		doc("C", "Only the report."),
	)
	if got := hitIDs(search(t, ix, "quarterly", "report")); !sameIDs(got, []string{"A", "B"}) {
		t.Errorf("Search(quarterly report) = %q, want [A B]", got)
	}
}

func TestAPhraseMatchesTheWordsTogetherInOrder(t *testing.T) {
	ix := openDocs(t,
		doc("A", "The quarterly report is due on Friday."),
		doc("B", "This report covers the quarterly planning meeting."),
	)
	// A phrase is double-quoted: find joins its arguments into one filter,
	// so a single argument holding a space is two words (filter language).
	for _, term := range []string{`"quarterly report"`, `"Quarterly  Report"`, `"quarterly, report"`} {
		hits := search(t, ix, term)
		if got := hitIDs(hits); !sameIDs(got, []string{"A"}) {
			t.Errorf("Search(%q) = %q, want [A]", term, got)
			continue
		}
		if s := strings.ToLower(hits[0].Snippet); !strings.Contains(s, "quarterly") || !strings.Contains(s, "report") {
			t.Errorf("Search(%q) snippet %q does not show the phrase", term, hits[0].Snippet)
		}
	}
	if got := hitIDs(search(t, ix, `"report quarterly"`)); len(got) != 0 {
		t.Errorf(`Search("report quarterly") = %q, want nothing (wrong order)`, got)
	}
}

func TestTextTermsCombineWithTagTerms(t *testing.T) {
	ix := openDocs(t,
		doc("A", "invoice 42 for client acme", "work"),
		doc("B", "invoice 17, paid in full", "work", "paid"),
		doc("C", "invoice for the plumber", "home"),
		doc("D", "meeting notes", "work"),
	)
	if got := hitIDs(search(t, ix, "invoice", "tag:work")); !sameIDs(got, []string{"A", "B"}) {
		t.Errorf("Search(invoice tag:work) = %q, want [A B]", got)
	}
	if got := hitIDs(search(t, ix, "tag:work", "invoice", "acme")); !sameIDs(got, []string{"A"}) {
		t.Errorf("Search(tag:work invoice acme) = %q, want [A]", got)
	}
	if got := hitIDs(search(t, ix, "invoice", "ext:txt")); !sameIDs(got, []string{"A", "B", "C"}) {
		t.Errorf("Search(invoice ext:txt) = %q, want [A B C]", got)
	}
}

func TestTagOnlyQueriesHaveNoSnippet(t *testing.T) {
	ix := openDocs(t, doc("A", "invoice", "work"))
	hits := search(t, ix, "tag:work")
	if got := hitIDs(hits); !sameIDs(got, []string{"A"}) {
		t.Fatalf("Search(tag:work) = %q, want [A]", got)
	}
	if hits[0].Snippet != "" {
		t.Errorf("snippet = %q, want empty for a tag-only query", hits[0].Snippet)
	}
}

func TestTheSnippetIsShort(t *testing.T) {
	long := strings.Repeat("lorem ipsum dolor sit amet ", 200) + "the invoice is here " + strings.Repeat("consectetur adipiscing elit ", 200)
	hits := search(t, openDocs(t, doc("A", long)), "invoice")
	if len(hits) != 1 {
		t.Fatalf("Search(invoice) = %v, want one hit", hits)
	}
	s := hits[0].Snippet
	if !strings.Contains(strings.ToLower(s), "invoice") || len(s) > 300 || strings.Contains(s, "\n") {
		t.Errorf("snippet %q (%d bytes): want a short single line around the match", s, len(s))
	}
}

func TestSearchResultsAreSortedByID(t *testing.T) {
	ix := openDocs(t, doc("C", "invoice invoice invoice"), doc("A", "an invoice"), doc("B", "invoice"))
	if got := hitIDs(search(t, ix, "invoice")); !slices.Equal(got, []string{"A", "B", "C"}) {
		t.Errorf("Search(invoice) = %q, want [A B C]", got)
	}
}

func TestQuerySyntaxInWordsIsLiteral(t *testing.T) {
	// Full-text engine operators in a user's words must not leak into the
	// query: they either match literally or fail as an invalid term, never
	// as a database error.
	ix := openDocs(t, doc("A", "I don't know NEAR the c++ code* here"))
	for _, term := range []string{"don't", "NEAR", "c++", "code*", "^here", `"unbalanced`, "x:y:z", "AND", "NOT", "++", "", `"`, "a OR b", "here NEAR/2 code", "text:here", "-x"} {
		for _, phrase := range []bool{false, true} {
			if _, err := ix.Search(query.Text{Value: term, Phrase: phrase}); err != nil && !errors.Is(err, index.ErrInvalidTerm) {
				t.Errorf("Search(%q) err = %v, want results or ErrInvalidTerm", term, err)
			}
		}
	}
	if got := hitIDs(search(t, ix, "don't")); !sameIDs(got, []string{"A"}) {
		t.Errorf("Search(don't) = %q, want [A]", got)
	}
	if got := hitIDs(search(t, ix, "NEAR")); !sameIDs(got, []string{"A"}) {
		t.Errorf("Search(NEAR) = %q, want [A] (a word, not an operator)", got)
	}
}

func TestReplaceDocsDropsOldText(t *testing.T) {
	ix := openDocs(t, doc("A", "invoice"), doc("B", "invoice"))
	if err := ix.ReplaceDocs([]index.Doc{doc("A", "receipt"), doc("C", "")}, "p2"); err != nil {
		t.Fatal(err)
	}
	if got := hitIDs(search(t, ix, "invoice")); len(got) != 0 {
		t.Errorf("Search(invoice) = %q, want nothing after replace", got)
	}
	if got := hitIDs(search(t, ix, "receipt")); !sameIDs(got, []string{"A"}) {
		t.Errorf("Search(receipt) = %q, want [A]", got)
	}
	if got := hitIDs(search(t, ix, "ext:txt")); !sameIDs(got, []string{"A", "C"}) {
		t.Errorf("Search(ext:txt) = %q, want [A C] (an item without text is still indexed)", got)
	}
	if pos, err := ix.Position(); err != nil || pos != "p2" {
		t.Errorf("Position = %q, %v; want p2", pos, err)
	}
}

func TestTextSurvivesReopening(t *testing.T) {
	dir := t.TempDir()
	ix, err := index.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := ix.ReplaceDocs([]index.Doc{doc("A", "invoice")}, "p1"); err != nil {
		t.Fatal(err)
	}
	ix.Close()
	ix, err = index.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	if got := hitIDs(search(t, ix, "invoice")); !sameIDs(got, []string{"A"}) {
		t.Errorf("after reopening, Search(invoice) = %q, want [A]", got)
	}
}
