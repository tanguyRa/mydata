package index_test

import (
	"errors"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/query"
)

func dated(id string, date time.Time, tags, system []string) item.Item {
	i := it(id, tags, system)
	i.EventDate = date
	return i
}

func utc(y int, m time.Month, d, h, min, s int) time.Time {
	return time.Date(y, m, d, h, min, s, 0, time.UTC)
}

func runQuery(t *testing.T, ix *index.Index, filter string) []string {
	t.Helper()
	e, err := query.Parse(filter)
	if err != nil {
		t.Fatalf("Parse(%q): %v", filter, err)
	}
	ids, err := ix.Query(e)
	if err != nil {
		t.Fatalf("Query(%q): %v", filter, err)
	}
	return ids
}

func TestQueryBooleanOperators(t *testing.T) {
	d := utc(2024, 1, 1, 0, 0, 0)
	ix := open(t,
		dated("A", d, []string{"a"}, md),
		dated("AC", d, []string{"a", "c"}, pdf),
		dated("B", d, []string{"b/sub"}, md),
		dated("C", d, []string{"c"}, pdf),
		dated("N", d, nil, nil),
	)
	cases := []struct {
		filter string
		want   []string
	}{
		{"tag:a", []string{"A", "AC"}},
		{"tag:a or tag:b", []string{"A", "AC", "B"}},
		{"(tag:a or tag:b) -tag:c", []string{"A", "B"}},
		{"-tag:a", []string{"B", "C", "N"}},
		{"-(tag:a or tag:b)", []string{"C", "N"}},
		{"-tag:a -tag:c", []string{"B", "N"}},
		{"tag:c tag:a or tag:b", []string{"AC"}},
		{"tag:a type:pdf", []string{"AC"}},
		{"type:pdf or tag:b", []string{"AC", "B", "C"}},
		{"-type:pdf", []string{"A", "B", "N"}},
		{"tag:a tag:b", nil},
		{"-tag:nothing", []string{"A", "AC", "B", "C", "N"}},
	}
	for _, c := range cases {
		if got := runQuery(t, ix, c.filter); !sameIDs(got, c.want) {
			t.Errorf("Query(%q) = %q, want %q", c.filter, got, c.want)
		}
	}
}

func TestQueryDates(t *testing.T) {
	ix := open(t,
		dated("before", utc(2023, 12, 31, 23, 59, 59), nil, nil),
		dated("first", utc(2024, 1, 1, 0, 0, 0), nil, nil),
		dated("middle", utc(2024, 3, 15, 12, 0, 0), nil, nil),
		dated("last", utc(2024, 6, 30, 23, 59, 59), nil, nil),
		dated("after", utc(2024, 7, 1, 0, 0, 0), nil, nil),
	)
	cases := []struct {
		filter string
		want   []string
	}{
		{"date:2024", []string{"after", "first", "last", "middle"}},
		{"date:2023", []string{"before"}},
		{"date:2024-03-15", []string{"middle"}},
		{"date:2024-01..2024-06", []string{"first", "last", "middle"}},
		{"date:<2024", []string{"before"}},
		{"date:<=2024-06", []string{"before", "first", "last", "middle"}},
		{"date:>2024-06", []string{"after"}},
		{"date:>=2024-07-01", []string{"after"}},
		{"-date:2024-01..2024-06", []string{"after", "before"}},
		{"date:2023 or date:>2024-06", []string{"after", "before"}},
	}
	for _, c := range cases {
		if got := runQuery(t, ix, c.filter); !sameIDs(got, c.want) {
			t.Errorf("Query(%q) = %q, want %q", c.filter, got, c.want)
		}
	}
}

// Event dates beyond what Unix nanoseconds hold (a user can set-date
// 1500-01-01) are filtered like any other.
func TestQueryDatesOutsideTheNanosecondRange(t *testing.T) {
	ix := open(t,
		dated("old", utc(1500, 1, 1, 0, 0, 0), nil, nil),
		dated("now", utc(2024, 1, 1, 0, 0, 0), nil, nil),
		dated("far", utc(3000, 1, 1, 0, 0, 0), nil, nil),
		dated("lastns", time.Date(2023, 12, 31, 23, 59, 59, 999999999, time.UTC), nil, nil),
	)
	cases := []struct {
		filter string
		want   []string
	}{
		{"date:<1700", []string{"old"}},
		{"date:>2300", []string{"far"}},
		{"date:2024", []string{"now"}},
		{"date:2023", []string{"lastns"}},
		{"date:1600..2500", []string{"lastns", "now"}},
		{"date:1500", []string{"old"}},
		{"-date:1500 -date:3000", []string{"lastns", "now"}},
	}
	for _, c := range cases {
		if got := runQuery(t, ix, c.filter); !sameIDs(got, c.want) {
			t.Errorf("Query(%q) = %q, want %q", c.filter, got, c.want)
		}
	}
}

func TestQueryThePRDExample(t *testing.T) {
	ix := open(t,
		dated("match", utc(2024, 5, 10, 12, 0, 0), []string{"x"}, pdf),
		dated("boundary", utc(2024, 4, 1, 0, 0, 0), []string{"x/sub"}, pdf),
		dated("paid", utc(2024, 5, 10, 12, 0, 0), []string{"x", "paid"}, pdf),
		dated("march", utc(2024, 3, 31, 23, 59, 59), []string{"x"}, pdf),
		dated("note", utc(2024, 6, 1, 0, 0, 0), []string{"x"}, md),
		dated("other", utc(2024, 7, 1, 0, 0, 0), []string{"y"}, pdf),
	)
	got := runQuery(t, ix, "tag:x type:pdf -tag:paid date:>2024-03")
	if want := []string{"boundary", "match"}; !sameIDs(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestQueryRejectsInvalidTagTerms(t *testing.T) {
	ix := open(t, dated("A", utc(2024, 1, 1, 0, 0, 0), []string{"a"}, nil))
	for _, e := range []query.Expr{
		query.Term{Key: "tag", Value: "has space"},
		query.Not{X: query.Term{Key: "tag", Value: "//"}},
	} {
		if ids, err := ix.Query(e); !errors.Is(err, index.ErrInvalidTerm) {
			t.Errorf("Query(%#v) = %q, %v; want ErrInvalidTerm", e, ids, err)
		}
	}
}
