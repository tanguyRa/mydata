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

// FuzzStringRoundTrip checks that any filter that parses prints to a
// filter that parses back to the same expression, and that printing is
// stable.
func FuzzStringRoundTrip(f *testing.F) {
	for _, s := range []string{
		"tag:invoice -tag:paid", "(tag:a or tag:b) -tag:c", `client:"acme (old)"`,
		`"a phrase" word`, "@invoices date:2024", "date:>2024-03", "date:2024-01..2024-06",
		"--tag:x", "from:alice@x.com", `tag:a"b`, "a or b or (c d)", "-@a or tag:x/y",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		e, err := query.Parse(in)
		if err != nil {
			return
		}
		got := query.String(e)
		back, err := query.Parse(got)
		if err != nil {
			t.Fatalf("Parse(String(Parse(%q))) = Parse(%q): %v", in, got, err)
		}
		if !reflect.DeepEqual(back, e) {
			t.Fatalf("Parse(%q) = %#v, want %#v (from %q)", got, back, e, in)
		}
		if again := query.String(back); again != got {
			t.Fatalf("String not stable: %q then %q", got, again)
		}
	})
}
