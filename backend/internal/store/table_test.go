package store_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/item"
)

const peopleCSV = "name,email,city\nAlice,alice@example.com,Timbuktu\nBob,bob@example.com,Lyon\nZoë,zoe@example.com,Nantes\n"

func currentTable(t *testing.T, it item.Item) item.Table {
	t.Helper()
	tb := it.Current().Table
	if tb == nil {
		t.Fatalf("%s: current version has no table", it.Name)
	}
	return *tb
}

func TestPutRecordsTheTableOfACSV(t *testing.T) {
	_, s := newStore(t)
	people := put(t, s, "people.csv", peopleCSV)
	tb := currentTable(t, people)
	if !slices.Equal(tb.Columns, []string{"name", "email", "city"}) || tb.Rows != 3 || tb.Error != "" {
		t.Errorf("people.csv table = %+v, want [name email city] 3 rows", tb)
	}
	// It is recorded: a reopened store (model rebuilt from the log) has it.
	got, err := s.Item(people.ID)
	if err != nil {
		t.Fatal(err)
	}
	if tb := currentTable(t, got); tb.Rows != 3 {
		t.Errorf("Item(people.csv) table = %+v, want 3 rows", tb)
	}
	semi := put(t, s, "semi.csv", "name;email;city\nAlice;alice@example.com;Paris\n")
	if tb := currentTable(t, semi); !slices.Equal(tb.Columns, []string{"name", "email", "city"}) || tb.Rows != 1 {
		t.Errorf("semi.csv table = %+v, want [name email city] 1 row", tb)
	}
}

func TestOtherItemsHaveNoTable(t *testing.T) {
	_, s := newStore(t)
	// Comma-separated text that is not named .csv is not a table.
	if it := put(t, s, "notes.txt", "a,b\n1,2\n"); it.Current().Table != nil {
		t.Errorf("notes.txt table = %+v, want none", it.Current().Table)
	}
}

func TestMalformedCSVIsStoredAndFlagged(t *testing.T) {
	_, s := newStore(t)
	const bad = "name,email\nAlice,\"unterminated Zanzibar\nBob,bob@example.com\n"
	it := put(t, s, "bad.csv", bad)
	if tb := currentTable(t, it); tb.Error == "" {
		t.Errorf("bad.csv table = %+v, want a parse error", tb)
	}
	var out bytes.Buffer
	if err := s.Get(it.ID, &out); err != nil || out.String() != bad {
		t.Errorf("Get(bad.csv) = %q, %v; want the bytes put", out.String(), err)
	}
	if got := findIDs(t, s, "Zanzibar"); !slices.Equal(got, []string{it.ID}) {
		t.Errorf("Find(Zanzibar) = %q, want [bad.csv]", got)
	}
}

func TestFindCSVByColumnRowsAndCells(t *testing.T) {
	_, s := newStore(t)
	people := put(t, s, "people.csv", peopleCSV)
	small := put(t, s, "small.csv", "name;phone\nAlice;555\n")
	put(t, s, "notes.txt", "email me\n")
	for _, c := range []struct {
		filter string
		want   []string
	}{
		{"column:email", []string{people.ID}},
		{"column:Phone", []string{small.ID}},
		{"column:fax", nil},
		{"rows:>2", []string{people.ID}},
		{"rows:<2", []string{small.ID}},
		{"Timbuktu", []string{people.ID}},
		{"alice@example.com", []string{people.ID}},
	} {
		if got := findIDs(t, s, c.filter); !sameIDs(got, c.want) {
			t.Errorf("Find(%q) = %q, want %q", c.filter, got, c.want)
		}
	}
}

func TestANewVersionHasItsOwnTable(t *testing.T) {
	_, s := newStore(t)
	people := put(t, s, "people.csv", peopleCSV)
	it, added, err := s.PutVersion(people.ID, strings.NewReader(peopleCSV+"Carol,carol@example.com,Brest\n"))
	if err != nil || !added {
		t.Fatalf("PutVersion: %v, added %v", err, added)
	}
	if tb := currentTable(t, it); tb.Rows != 4 {
		t.Errorf("new version table = %+v, want 4 rows", tb)
	}
	if tb := it.Versions[0].Table; tb == nil || tb.Rows != 3 {
		t.Errorf("first version table = %+v, want 3 rows", tb)
	}
	if got := findIDs(t, s, "rows:4"); !slices.Equal(got, []string{people.ID}) {
		t.Errorf("Find(rows:4) = %q, want [people.csv]", got)
	}
}

func sameIDs(got, want []string) bool {
	return len(got) == len(want) && (len(got) == 0 || slices.Equal(got, sorted(want...)))
}
