package index_test

import (
	"errors"
	"testing"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/query"
)

var csvTags = []string{"ext:csv", "source:cli", "type:csv"}

// table is a CSV item whose current version has the given table.
func table(id string, columns []string, rows int) item.Item {
	i := it(id, nil, csvTags)
	i.ContentType = "text/csv; charset=utf-8"
	i.Versions = []item.Version{{Size: 1, Table: &item.Table{Columns: columns, Rows: rows}}}
	return i
}

func TestQueryColumnsAndRows(t *testing.T) {
	broken := it("broken", nil, csvTags)
	broken.Versions = []item.Version{{Size: 1, Table: &item.Table{Error: "bare quote in field"}}}
	ix := open(t,
		table("people", []string{"name", "email", "city"}, 3),
		table("phones", []string{"Name", "Phone"}, 1),
		table("big", []string{"id", "Amount", "first name"}, 5000),
		table("empty", []string{"email"}, 0),
		broken,
		it("note", nil, md),
	)
	cases := []struct {
		filter string
		want   []string
	}{
		{"column:email", []string{"empty", "people"}},
		{"column:EMAIL", []string{"empty", "people"}},
		{"column:name", []string{"people", "phones"}},
		{"column:phone", []string{"phones"}},
		{"column:amount", []string{"big"}},
		{`column:"first name"`, []string{"big"}},
		{"column:first", nil},
		{"column:fax", nil},
		{"rows:>2", []string{"big", "people"}},
		{"rows:<2", []string{"empty", "phones"}},
		{"rows:>=3", []string{"big", "people"}},
		{"rows:<=3", []string{"empty", "people", "phones"}},
		{"rows:3", []string{"people"}},
		{"rows:>1000", []string{"big"}},
		{"rows:0", []string{"empty"}},
		{"column:email rows:>2", []string{"people"}},
		// Items that are not (parsed) tables have no rows: a negation
		// takes them in.
		{"-rows:>2", []string{"broken", "empty", "note", "phones"}},
		{"-column:email", []string{"big", "broken", "note", "phones"}},
	}
	for _, c := range cases {
		if got := runQuery(t, ix, c.filter); !sameIDs(got, c.want) {
			t.Errorf("Query(%q) = %q, want %q", c.filter, got, c.want)
		}
	}
}

func TestQueryRejectsInvalidRowCounts(t *testing.T) {
	ix := open(t, table("people", []string{"name"}, 3))
	for _, f := range []string{"rows:many", "rows:>", "rows:>=x", "rows:-1", "rows:1.5"} {
		e, err := query.Parse(f)
		if err != nil {
			t.Errorf("Parse(%q): %v", f, err)
			continue
		}
		if _, err := ix.Query(e); !errors.Is(err, index.ErrInvalidTerm) {
			t.Errorf("Query(%q) error = %v, want ErrInvalidTerm", f, err)
		}
	}
}

func TestSyncSeesANewTable(t *testing.T) {
	ix := open(t, table("people", []string{"name"}, 3))
	grown := table("people", []string{"name", "email"}, 4)
	if err := ix.Sync([]item.Item{grown}, "p2", &fakeTexts{}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if got := runQuery(t, ix, "column:email rows:4"); !sameIDs(got, []string{"people"}) {
		t.Errorf("after Sync, Query(column:email rows:4) = %q, want [people]", got)
	}
}
