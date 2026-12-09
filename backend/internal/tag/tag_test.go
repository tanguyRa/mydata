package tag_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/tanguy/mydata/backend/internal/tag"
)

func TestNormalize(t *testing.T) {
	for raw, want := range map[string]string{
		"work":               "work",
		"work/clientA":       "work/clientA",
		" work/clientA ":     "work/clientA",
		"/work/clientA/":     "work/clientA",
		"work//clientA":      "work/clientA",
		"Work/ClientA":       "Work/ClientA",
		"client:acme":        "client:acme",
		"from:alice@x.com":   "from:alice@x.com",
		"projet/été":         "projet/été",
		"invoice-2024_q1.v2": "invoice-2024_q1.v2",
	} {
		got, err := tag.Normalize(raw)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestNormalizeRejectsMalformedTags(t *testing.T) {
	for _, raw := range []string{"", "   ", "/", "//", "my tag", "work/\tx", "a\nb", "client:", ":acme", "bell\a"} {
		if got, err := tag.Normalize(raw); !errors.Is(err, tag.ErrInvalid) {
			t.Errorf("Normalize(%q) = %q, %v; want ErrInvalid", raw, got, err)
		}
	}
}

// Filter terms with these keys mean something else, so a tag with one of
// them could never be found.
func TestNormalizeRejectsReservedKeys(t *testing.T) {
	for _, raw := range []string{"tag:x", "date:2024", "linked:01J", "links-to:01J", "linked-from:01J/references"} {
		if got, err := tag.Normalize(raw); !errors.Is(err, tag.ErrInvalid) {
			t.Errorf("Normalize(%q) = %q, %v; want ErrInvalid", raw, got, err)
		}
	}
	for _, raw := range []string{"dates:x", "linker:x", "work/linked:x"} {
		if _, err := tag.Normalize(raw); err != nil {
			t.Errorf("Normalize(%q): %v, want it allowed", raw, err)
		}
	}
}

func TestIsSystem(t *testing.T) {
	for tg, want := range map[string]bool{
		"type:markdown": true,
		"ext:pdf":       true,
		"source:cli":    true,
		"work":          false,
		"client:acme":   false,
		"types:x":       false,
		"type/x":        false,
		// import/<path> (ADR-0003), derived by `mydata import`.
		"import":           true,
		"import/docs":      true,
		"import/docs/work": true,
		"imports/x":        false,
		"important":        false,
		"work/import":      false,
	} {
		if got := tag.IsSystem(tg); got != want {
			t.Errorf("IsSystem(%q) = %v, want %v", tg, got, want)
		}
	}
}

func TestSystemTagsDerivedOnPut(t *testing.T) {
	cases := []struct {
		file, contentType, source string
		want                      []string
	}{
		{"a.md", "text/markdown; charset=utf-8", tag.SourceCLI, []string{"ext:md", "source:cli", "type:markdown"}},
		{"b.PDF", "application/pdf", tag.SourceCLI, []string{"ext:pdf", "source:cli", "type:pdf"}},
		{"notes.txt", "text/plain; charset=utf-8", tag.SourceCLI, []string{"ext:txt", "source:cli", "type:text"}},
		{"data.csv", "text/csv; charset=utf-8", tag.SourceCLI, []string{"ext:csv", "source:cli", "type:csv"}},
		{"photo.JPG", "image/jpeg", tag.SourceCLI, []string{"ext:jpg", "source:cli", "type:image"}},
		{"blob", "application/octet-stream", tag.SourceCLI, []string{"source:cli", "type:binary"}},
		{"archive.tar.gz", "application/x-gzip", tag.SourceCLI, []string{"ext:gz", "source:cli", "type:binary"}},
		{"page.html", "text/html; charset=utf-8", "", []string{"ext:html", "type:text"}},
		{".bashrc", "text/plain; charset=utf-8", "", []string{"type:text"}},
	}
	for _, c := range cases {
		if got := tag.System(c.file, c.contentType, c.source); !reflect.DeepEqual(got, c.want) {
			t.Errorf("System(%q, %q, %q) = %q, want %q", c.file, c.contentType, c.source, got, c.want)
		}
	}
}

func TestImportTagOfAFolder(t *testing.T) {
	for dir, want := range map[string]string{
		".":            "import",
		"":             "import",
		"docs":         "import/docs",
		"docs/work":    "import/docs/work",
		"My Documents": "import/My_Documents",
		".hidden/x":    "import/.hidden/x",
	} {
		if got := tag.Import(dir); got != want {
			t.Errorf("Import(%q) = %q, want %q", dir, got, want)
		}
		if !tag.IsSystem(tag.Import(dir)) {
			t.Errorf("Import(%q) is not a system tag", dir)
		}
	}
}
