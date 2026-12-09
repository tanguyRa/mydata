package extract_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/extract"
)

func parseCSV(t *testing.T, in string) extract.Table {
	t.Helper()
	tb, err := extract.CSV([]byte(in))
	if err != nil {
		t.Fatalf("CSV(%q): %v", in, err)
	}
	return tb
}

func TestCSVHeaderAndRowCount(t *testing.T) {
	tb := parseCSV(t, "name,email,city\nAlice,alice@example.com,Paris\nBob,bob@example.com,Lyon\nZoë,zoe@example.com,Nantes\n")
	if tb.Delimiter != ',' || !slices.Equal(tb.Columns, []string{"name", "email", "city"}) || tb.Rows != 3 {
		t.Errorf("CSV = %+v; want ',' [name email city] 3 rows", tb)
	}
}

func TestCSVDetectsTheDelimiter(t *testing.T) {
	for _, c := range []struct {
		name, in string
		delim    rune
	}{
		{"semicolon", "name;email;city\nAlice;alice@example.com;Paris\nBob;bob@example.com;Lyon\n", ';'},
		{"tab", "name\temail\tcity\nAlice\talice@example.com\tParis\nBob\tbob@example.com\tLyon\n", '\t'},
		{"comma with semicolons in a quoted field", "name,email,city\nAlice,\"a;b;c\",Paris\nBob,bob@example.com,Lyon\n", ','},
		{"semicolon with commas in values", "name;email;city\n\"Smith, Alice\";alice@example.com;Paris\nBob;bob@example.com;\"Lyon, France\"\n", ';'},
	} {
		tb, err := extract.CSV([]byte(c.in))
		if err != nil {
			t.Errorf("%s: CSV: %v", c.name, err)
			continue
		}
		if tb.Delimiter != c.delim || !slices.Equal(tb.Columns, []string{"name", "email", "city"}) || tb.Rows != 2 {
			t.Errorf("%s: CSV = %+v; want %q [name email city] 2 rows", c.name, tb, c.delim)
		}
	}
}

func TestCSVCountsRecordsNotLines(t *testing.T) {
	// A quoted field may hold newlines; no trailing newline; CRLF endings.
	tb := parseCSV(t, "name,note\r\nAlice,\"line one\nline two\"\r\nBob,short")
	if !slices.Equal(tb.Columns, []string{"name", "note"}) || tb.Rows != 2 {
		t.Errorf("CSV = %+v; want [name note] 2 rows", tb)
	}
}

func TestCSVHeaderOnlyAndSingleColumn(t *testing.T) {
	if tb := parseCSV(t, "name,email\n"); !slices.Equal(tb.Columns, []string{"name", "email"}) || tb.Rows != 0 {
		t.Errorf("header only: CSV = %+v; want [name email] 0 rows", tb)
	}
	if tb := parseCSV(t, "name\nAlice\nBob\n"); !slices.Equal(tb.Columns, []string{"name"}) || tb.Rows != 2 {
		t.Errorf("single column: CSV = %+v; want [name] 2 rows", tb)
	}
}

func TestCSVDropsAByteOrderMark(t *testing.T) {
	// Spreadsheet exports often start with a UTF-8 BOM.
	tb := parseCSV(t, "\xef\xbb\xbfname;email\nAlice;alice@example.com\n")
	if !slices.Equal(tb.Columns, []string{"name", "email"}) || tb.Rows != 1 {
		t.Errorf("CSV = %+v; want [name email] 1 row", tb)
	}
}

func TestRaggedRowsAreRows(t *testing.T) {
	// Real-world files often drop trailing empty fields: still a table.
	tb := parseCSV(t, "name,email,city\nAlice,alice@example.com\nBob,bob@example.com,Lyon,extra\n")
	if !slices.Equal(tb.Columns, []string{"name", "email", "city"}) || tb.Rows != 2 {
		t.Errorf("CSV = %+v; want [name email city] 2 rows", tb)
	}
}

func TestLatin1ColumnNames(t *testing.T) {
	// A spreadsheet export in Windows-1252: Prénom, Société.
	tb := parseCSV(t, "Pr\xe9nom;Soci\xe9t\xe9\nZo\xeb;ACME\n")
	if !slices.Equal(tb.Columns, []string{"Prénom", "Société"}) {
		t.Errorf("CSV columns = %q; want [Prénom Société]", tb.Columns)
	}
}

func TestOversizedRecordsAreAnError(t *testing.T) {
	long := strings.Repeat("x", 5<<20)
	for name, in := range map[string]string{
		"header":               strings.Repeat("col,", 20000) + "last\n1\n",
		"unterminated quote":   "name,note\nAlice,\"" + long + "\n",
		"one huge data record": "name\n" + long + "\n",
	} {
		if _, err := extract.CSV([]byte(in)); !errors.Is(err, extract.ErrRecordTooLarge) {
			t.Errorf("%s: CSV error = %v, want ErrRecordTooLarge", name, err)
		}
	}
}

func TestMalformedCSVIsAnError(t *testing.T) {
	for _, in := range []string{
		"name,email\nAlice,\"unterminated\nBob,bob@example.com\n",
		"name,size\nscreen,15\" wide\n",
	} {
		if tb, err := extract.CSV([]byte(in)); err == nil {
			t.Errorf("CSV(%q) = %+v, nil; want a parse error", in, tb)
		}
	}
}

func TestCSVCellsAreFullText(t *testing.T) {
	in := "name,email,city\nAlice,alice@example.com,Timbuktu\n"
	got, ok := extract.Text("text/csv; charset=utf-8", []byte(in))
	if !ok || !strings.Contains(got, "Timbuktu") {
		t.Errorf("Text(text/csv) = %q, %v; want text holding the cells", got, ok)
	}
	if !extract.Has("text/csv; charset=utf-8", int64(len(in))) {
		t.Errorf("Has(text/csv) = false, want true")
	}
	// Malformed CSV is still text.
	bad := "name,email\nAlice,\"unterminated Zanzibar\n"
	if got, ok := extract.Text("text/csv; charset=utf-8", []byte(bad)); !ok || !strings.Contains(got, "Zanzibar") {
		t.Errorf("Text(malformed csv) = %q, %v; want its text", got, ok)
	}
}
