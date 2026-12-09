package query_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/query"
)

func tg(v string) query.Term { return query.Term{Key: "tag", Value: v} }

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestParseTrees(t *testing.T) {
	cases := []struct {
		in   string
		want query.Expr
	}{
		{"tag:x", tg("x")},
		{"  tag:x  ", tg("x")},
		{"type:pdf", query.Term{Key: "type", Value: "pdf"}},
		{"client:acme", query.Term{Key: "client", Value: "acme"}},
		{"import:photos/2024", query.Term{Key: "import", Value: "photos/2024"}},
		{"tag:a tag:b", query.And{tg("a"), tg("b")}},
		{"tag:a tag:b tag:c", query.And{tg("a"), tg("b"), tg("c")}},
		{"-tag:a", query.Not{X: tg("a")}},
		{"tag:a or tag:b", query.Or{tg("a"), tg("b")}},
		{"tag:a or tag:b or tag:c", query.Or{tg("a"), tg("b"), tg("c")}},
		{"(tag:a)", tg("a")},
		{"((tag:a))", tg("a")},
		{"(tag:a or tag:b) -tag:c", query.And{query.Or{tg("a"), tg("b")}, query.Not{X: tg("c")}}},
		{"(tag:a or tag:b)-tag:c", query.And{query.Or{tg("a"), tg("b")}, query.Not{X: tg("c")}}},
		{"-(tag:a or tag:b)", query.Not{X: query.Or{tg("a"), tg("b")}}},
		// or binds tighter than the implicit AND.
		{"tag:c tag:a or tag:b", query.And{tg("c"), query.Or{tg("a"), tg("b")}}},
		{"tag:a or tag:b tag:c", query.And{query.Or{tg("a"), tg("b")}, tg("c")}},
		{"(tag:a tag:b) or tag:c", query.Or{query.And{tg("a"), tg("b")}, tg("c")}},
		// Nested groups of the same kind flatten.
		{"tag:a (tag:b tag:c)", query.And{tg("a"), tg("b"), tg("c")}},
		{"tag:a or (tag:b or tag:c)", query.Or{tg("a"), tg("b"), tg("c")}},
		// Quoted values.
		{`tag:"work/clientA"`, tg("work/clientA")},
		{`subject:"hello world"`, query.Term{Key: "subject", Value: "hello world"}},
		{`client:"acme (old)" tag:x`, query.And{query.Term{Key: "client", Value: "acme (old)"}, tg("x")}},
		// or is a keyword only on its own; "orange" is not.
		{"tag:or", tg("or")},
	}
	for _, c := range cases {
		got, err := query.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Parse(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
}

func TestParseDates(t *testing.T) {
	cases := []struct {
		in       string
		from, to time.Time
	}{
		{"date:2024", day(2024, 1, 1), day(2025, 1, 1)},
		{"date:2024-03", day(2024, 3, 1), day(2024, 4, 1)},
		{"date:2024-12", day(2024, 12, 1), day(2025, 1, 1)},
		{"date:2024-03-15", day(2024, 3, 15), day(2024, 3, 16)},
		{"date:2024-02-29", day(2024, 2, 29), day(2024, 3, 1)},
		{"date:>2024-03", day(2024, 4, 1), time.Time{}},
		{"date:>=2024-03", day(2024, 3, 1), time.Time{}},
		{"date:<2020", time.Time{}, day(2020, 1, 1)},
		{"date:<=2024", time.Time{}, day(2025, 1, 1)},
		{"date:<=2024-03-15", time.Time{}, day(2024, 3, 16)},
		{"date:2024-01..2024-06", day(2024, 1, 1), day(2024, 7, 1)},
		{"date:2024-01-15..2024-02", day(2024, 1, 15), day(2024, 3, 1)},
		{"date:2023..2024", day(2023, 1, 1), day(2025, 1, 1)},
		{`date:"2024-03"`, day(2024, 3, 1), day(2024, 4, 1)},
	}
	for _, c := range cases {
		got, err := query.Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		want := query.Date{From: c.from, To: c.to}
		d, ok := got.(query.Date)
		if !ok || !d.From.Equal(want.From) || !d.To.Equal(want.To) || d.From.IsZero() != want.From.IsZero() || d.To.IsZero() != want.To.IsZero() {
			t.Errorf("Parse(%q) = %#v, want [%v, %v)", c.in, got, c.from, c.to)
		}
	}
}

func TestParseThePRDExample(t *testing.T) {
	got, err := query.Parse("tag:x type:pdf -tag:paid date:>2024-03")
	if err != nil {
		t.Fatal(err)
	}
	want := query.And{
		tg("x"),
		query.Term{Key: "type", Value: "pdf"},
		query.Not{X: tg("paid")},
		query.Date{From: day(2024, 4, 1)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestParseErrorsCarryTheirPosition(t *testing.T) {
	cases := []struct {
		in  string
		pos int
	}{
		{"", 0},                      // nothing to match
		{"   ", 3},                   // nothing to match
		{"tag:(oops", 4},             // parenthesis inside a term
		{"tag:", 4},                  // empty value
		{":x", 0},                    // empty key
		{"(tag:a", 6},                // unclosed group
		{"tag:a )", 6},               // unmatched )
		{"()", 1},                    // empty group
		{"tag:a or", 8},              // or without a right operand
		{"or tag:a", 0},              // or without a left operand
		{"tag:a or or tag:b", 9},     // or twice
		{"-", 1},                     // nothing negated
		{`tag:"work`, 4},             // unterminated quote
		{"date:2024-13", 5},          // no such month
		{"date:2024-02-30", 5},       // no such day
		{"date:24", 5},               // not a year
		{"date:>", 5},                // nothing to compare with
		{"date:2024..", 5},           // open range
		{"date:2024-06..2024-01", 5}, // reversed range
		{"tag:a date:x", 11},
		{"date:0000", 5},  // year 0 (its end is the zero time, unbounded)
		{"date:<0001", 5}, // nothing is before year 1
	}
	for _, c := range cases {
		e, err := query.Parse(c.in)
		var qe *query.Error
		if !errors.As(err, &qe) {
			t.Errorf("Parse(%q) = %#v, %v; want a *query.Error", c.in, e, err)
			continue
		}
		if qe.Pos != c.pos {
			t.Errorf("Parse(%q): error at %d (%s), want at %d", c.in, qe.Pos, qe.Msg, c.pos)
		}
		if qe.Msg == "" {
			t.Errorf("Parse(%q): empty message", c.in)
		}
	}
}
