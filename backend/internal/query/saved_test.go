package query_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/tanguy/mydata/backend/internal/query"
)

func TestParseSavedFilterReferences(t *testing.T) {
	cases := []struct {
		in   string
		want query.Expr
	}{
		{"@invoices", query.Saved{Name: "invoices"}},
		{"@invoices date:2024", query.And{query.Saved{Name: "invoices"}, query.Date{From: day(2024, 1, 1), To: day(2025, 1, 1)}}},
		{"-@invoices", query.Not{X: query.Saved{Name: "invoices"}}},
		{"@a or @b", query.Or{query.Saved{Name: "a"}, query.Saved{Name: "b"}}},
		{"(@my-filter_2.x) tag:x", query.And{query.Saved{Name: "my-filter_2.x"}, tg("x")}},
		// Inside a value, @ is an ordinary character.
		{"from:alice@x.com", query.Term{Key: "from", Value: "alice@x.com"}},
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

func TestParseEmptySavedFilterNameIsAnError(t *testing.T) {
	for _, in := range []string{"@", "tag:x @", "@ tag:x"} {
		_, err := query.Parse(in)
		var qe *query.Error
		if !errors.As(err, &qe) {
			t.Errorf("Parse(%q) error = %v, want a *query.Error", in, err)
		}
	}
}
