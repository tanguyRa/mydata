package extract_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/extract"
)

const markdown = "text/markdown; charset=utf-8"

func extractMD(t *testing.T, md string) extract.Content {
	t.Helper()
	c, ok := extract.Extract(markdown, []byte(md))
	if !ok {
		t.Fatalf("Extract(markdown) has no content, want the Markdown extractor")
	}
	return c
}

func checkTags(t *testing.T, md string, want ...string) {
	t.Helper()
	got := extractMD(t, md).Tags
	if want == nil {
		want = []string{}
	}
	if got == nil {
		got = []string{}
	}
	if !slices.Equal(got, want) {
		t.Errorf("Tags of %q = %q, want %q", md, got, want)
	}
}

func TestFrontMatterTagsDateAndHashtags(t *testing.T) {
	md := "---\ntags: [project/alpha]\ndate: 2023-04-05\n---\n# Plan\n\nA thought #idea\n"
	c := extractMD(t, md)
	if want := []string{"idea", "project/alpha"}; !slices.Equal(c.Tags, want) {
		t.Errorf("Tags = %q, want %q", c.Tags, want)
	}
	if want := time.Date(2023, 4, 5, 0, 0, 0, 0, time.UTC); !c.Date.Equal(want) {
		t.Errorf("Date = %v, want %v", c.Date, want)
	}
	if !strings.Contains(c.Text, "A thought") {
		t.Errorf("Text = %q, want the body", c.Text)
	}
}

func TestFrontMatterTagsAsListStringOrBlockList(t *testing.T) {
	checkTags(t, "---\ntags: [a, b/c]\n---\nbody\n", "a", "b/c")
	checkTags(t, "---\ntags: solo\n---\nbody\n", "solo")
	checkTags(t, "---\ntags: one, two\n---\nbody\n", "one", "two")
	checkTags(t, "---\ntags:\n  - x\n  - y/z\n---\nbody\n", "x", "y/z")
}

func TestHashtagsInTheBody(t *testing.T) {
	checkTags(t, "Meet #work/clientA about #idea, then #later.\n", "idea", "later", "work/clientA")
	checkTags(t, "#start of a line is a tag\n", "start")
	checkTags(t, "#idea twice #idea\n", "idea")
}

func TestHeadingsCodeAndURLFragmentsAreNotTags(t *testing.T) {
	checkTags(t, "# Heading\n## Sub heading\n")
	checkTags(t, "Some `#notatag` inline code\n")
	checkTags(t, "```\n#notatag in a fence\n```\n")
	checkTags(t, "~~~sh\necho #notatag\n~~~\n")
	checkTags(t, "See https://example.com/page#section and [x](other.md#part)\n")
	checkTags(t, "an issue#42 glued to a word\n")
	checkTags(t, "```\n#notatag\n```\nafter the fence #real\n", "real")
}

func TestHashtagsInAHeadingsTextAreTags(t *testing.T) {
	// Decision: the heading marker is no tag, but a heading's text is text
	// like any other (as in Obsidian).
	checkTags(t, "# Meeting notes #work\n", "work")
	checkTags(t, "#nospace is a hashtag, not a heading\n", "nospace")
}

func TestFrontMatterIsNotBodyText(t *testing.T) {
	c := extractMD(t, "---\nauthor: alice\ntags: [x]\n---\nThe body.\n")
	if strings.Contains(c.Text, "author") || strings.Contains(c.Text, "tags") || strings.Contains(c.Text, "---") {
		t.Errorf("Text = %q, want no front matter keys", c.Text)
	}
	if !strings.Contains(c.Text, "The body.") {
		t.Errorf("Text = %q, want the body", c.Text)
	}
}

// Other scalar front matter keys (decision, M1-08): their value is
// searchable text, and when `key:value` is a valid tag whose key is
// neither reserved nor a system key it is also a derived tag.
func TestOtherScalarKeysBecomeKeyValueTagsAndText(t *testing.T) {
	c := extractMD(t, "---\nauthor: alice\ntitle: Quarterly plan\ntype: meeting\n---\nbody\n")
	if want := []string{"author:alice"}; !slices.Equal(c.Tags, want) {
		t.Errorf("Tags = %q, want %q (title has a space, type is a system key)", c.Tags, want)
	}
	for _, w := range []string{"alice", "Quarterly plan"} {
		if !strings.Contains(c.Text, w) {
			t.Errorf("Text = %q, want the value %q searchable", c.Text, w)
		}
	}
}

func TestInvalidOrSystemTagsAreDropped(t *testing.T) {
	checkTags(t, "---\ntags: [ok, \"type:pdf\", \"date:2020\", \"\"]\n---\n", "ok")
}

func TestFrontMatterDateForms(t *testing.T) {
	for md, want := range map[string]time.Time{
		"---\ndate: 2023-04-05\n---\n":                time.Date(2023, 4, 5, 0, 0, 0, 0, time.UTC),
		"---\ndate: 2023-04-05T10:30:00+02:00\n---\n": time.Date(2023, 4, 5, 8, 30, 0, 0, time.UTC),
		"---\ndate: \"2023-04-05\"\n---\n":            time.Date(2023, 4, 5, 0, 0, 0, 0, time.UTC),
	} {
		if got := extractMD(t, md).Date; !got.Equal(want) {
			t.Errorf("Date of %q = %v, want %v", md, got, want)
		}
	}
	for _, md := range []string{"---\ndate: someday\n---\n", "no front matter\n", "---\ntitle: x\n---\n"} {
		if got := extractMD(t, md).Date; !got.IsZero() {
			t.Errorf("Date of %q = %v, want none", md, got)
		}
	}
}

func TestNoFrontMatterOrBrokenFrontMatter(t *testing.T) {
	// A leading --- that is never closed is body text, not front matter.
	c := extractMD(t, "---\ntags: [x]\nno closing fence #y\n")
	if !strings.Contains(c.Text, "no closing fence") {
		t.Errorf("Text = %q, want the unclosed block kept as body", c.Text)
	}
	// A horizontal rule later in the body is not front matter.
	checkTags(t, "intro\n\n---\ntags: [x]\n---\n")
}

func TestPlainTextHasNoDerivedTags(t *testing.T) {
	c, ok := extract.Extract(plain, []byte("a #hashtag in plain text\n---\ndate: 2023-04-05\n"))
	if !ok || len(c.Tags) != 0 || !c.Date.IsZero() {
		t.Errorf("Extract(text/plain) = %+v, %v; want text only", c, ok)
	}
	if !strings.Contains(c.Text, "#hashtag") {
		t.Errorf("Text = %q, want the plain text", c.Text)
	}
}

func TestTextIsExtractText(t *testing.T) {
	md := "---\ntags: [x]\n---\nbody words\n"
	text, ok := extract.Text(markdown, []byte(md))
	c, cok := extract.Extract(markdown, []byte(md))
	if !ok || !cok || text != c.Text {
		t.Errorf("Text = %q, %v; Extract.Text = %q, %v; want equal", text, ok, c.Text, cok)
	}
	if !extract.Has(markdown, int64(len(md))) {
		t.Errorf("Has(markdown) = false, want true")
	}
}

func TestFrontMatterAliasesAreNotExpanded(t *testing.T) {
	// A "billion laughs" document: expanding its aliases would build 10^10
	// strings.
	var b strings.Builder
	b.WriteString("---\na: &a [x, x, x, x, x, x, x, x, x, x]\n")
	prev := "a"
	for _, n := range []string{"b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		b.WriteString(n + ": &" + n + " [" + strings.TrimSuffix(strings.Repeat("*"+prev+", ", 10), ", ") + "]\n")
		prev = n
	}
	b.WriteString("tags: *j\n---\nbody #idea\n")
	done := make(chan extract.Content)
	go func() { done <- extractMD(t, b.String()) }()
	select {
	case c := <-done:
		if !slices.Equal(c.Tags, []string{"idea"}) {
			t.Errorf("Tags = %q, want [idea]", c.Tags)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Extract of an alias bomb did not return")
	}
}

func TestOversizedFrontMatterDeclaresNothing(t *testing.T) {
	md := "---\ntags: [big]\nfiller: " + strings.Repeat("x", extract.MaxFrontMatter) + "\n---\nbody #idea\n"
	c := extractMD(t, md)
	if !slices.Equal(c.Tags, []string{"idea"}) {
		t.Errorf("Tags = %q, want [idea] (front matter too large to parse)", c.Tags)
	}
	if strings.Contains(c.Text, "filler") || strings.Contains(c.Text, "xxx") {
		t.Errorf("Text holds the front matter, want the body only")
	}
}
