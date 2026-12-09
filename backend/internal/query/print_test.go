package query_test

import (
	"reflect"
	"testing"

	"github.com/tanguy/mydata/backend/internal/query"
)

func TestStringIsCanonicalAndParsesBack(t *testing.T) {
	cases := []struct{ in, want string }{
		{"tag:invoice  -tag:paid", "tag:invoice -tag:paid"},
		{"tag:c tag:a or tag:b", "tag:c tag:a or tag:b"},
		{"(tag:a tag:b) or tag:c", "(tag:a tag:b) or tag:c"},
		{"-(tag:a or tag:b) -(tag:c tag:d)", "-(tag:a or tag:b) -(tag:c tag:d)"},
		{"((tag:a))", "tag:a"},
		{`client:"acme (old)" "a phrase" word`, `client:"acme (old)" "a phrase" word`},
		{"@invoices date:2024", "@invoices date:2024"},
		{"date:2024-03 date:2024-03-15", "date:2024-03 date:2024-03-15"},
		{"date:>2024-03", "date:>=2024-04-01"},
		{"date:<=2024", "date:<2025-01-01"},
		{"date:2024-01..2024-06", "date:2024-01-01..2024-06-30"},
		{"date:2024-01..2024-12", "date:2024"},
		{"--tag:x", "--tag:x"},
		{"from:alice@x.com", "from:alice@x.com"},
	}
	for _, c := range cases {
		e, err := query.Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		got := query.String(e)
		if got != c.want {
			t.Errorf("String(Parse(%q)) = %q, want %q", c.in, got, c.want)
		}
		back, err := query.Parse(got)
		if err != nil {
			t.Errorf("Parse(%q) (printed): %v", got, err)
		} else if !reflect.DeepEqual(back, e) {
			t.Errorf("Parse(String(Parse(%q))) = %#v, want %#v", c.in, back, e)
		}
	}
}
