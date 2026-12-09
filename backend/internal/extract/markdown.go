package extract

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/tanguy/mydata/backend/internal/tag"
)

// Markdown extraction (M1-08). A note organises itself:
//
//   - YAML front matter: a block opening the file between two `---` lines
//     (the closing one may be `...`). An unclosed block is body text.
//     Front matter is never body text, so its keys are not searchable.
//     It is parsed into a yaml.Node tree, which leaves aliases unexpanded
//     (no alias bombs); front matter over MaxFrontMatter is not parsed (it
//     declares nothing), nor is YAML that fails to parse.
//   - `tags:` is a list (`[a, b/c]`, or a block list) or a string, split
//     at commas and whitespace; each entry is a derived tag (a leading `#`
//     dropped).
//   - `date:` is the event date the content declares: a date
//     (2023-04-05, midnight UTC) or a date and time (RFC 3339; without a
//     zone, UTC). A value that is not a date is ignored.
//   - Other keys with a scalar value (decision): the value is searchable
//     text, and `key:value` is also a derived tag when it is a valid tag
//     (no whitespace, a key that is not reserved) outside the system
//     namespaces. `author: alice` gives `author:alice`; `title: Quarterly
//     plan` only the searchable words. Lists and maps other than `tags:`
//     are ignored.
//   - Body #hashtags are derived tags, hierarchical ones included
//     (`#work/clientA`): a `#` at the start of a line or after whitespace
//     or an opening bracket or quote, followed by letters, digits, `_`,
//     `-` and `/`, with at least one letter. Not tags: heading markers
//     (`# Heading`), fenced code blocks (``` and ~~~), inline code spans
//     and a `#` glued to a word (URL fragments, `issue#42`). A heading's
//     text is text like any other (decision, as in Obsidian): `# Notes
//     #work` gives `work`. Indented code blocks are not told apart from
//     indented list items, so their hashtags count.
//
// Every derived tag is normalised (package tag); invalid or system tags
// are dropped.

// markdown extracts a Markdown document.
func markdown(b []byte) Content {
	text := plainText(b)
	front, body, ok := splitFrontMatter(text)
	var c Content
	tags := map[string]bool{}
	if ok {
		var values []string
		c.Date, values = frontMatter(front, tags)
		if len(values) > 0 {
			body += "\n" + strings.Join(values, "\n")
		}
	}
	hashtags(body, tags)
	c.Text = body
	for t := range tags {
		c.Tags = append(c.Tags, t)
	}
	slices.Sort(c.Tags)
	return c
}

// splitFrontMatter splits text into its front matter and body; ok is
// false when text opens with no (closed) front matter.
func splitFrontMatter(text string) (front, body string, ok bool) {
	first, rest, found := strings.Cut(text, "\n")
	if !found || strings.TrimRight(first, " \t\r") != "---" {
		return "", text, false
	}
	off := 0
	for off < len(rest) {
		line, _, _ := strings.Cut(rest[off:], "\n")
		end := off + len(line) + 1
		if l := strings.TrimRight(line, " \t\r"); l == "---" || l == "..." {
			return rest[:off], rest[min(end, len(rest)):], true
		}
		off = end
	}
	return "", text, false
}

// MaxFrontMatter is the size of the largest front matter parsed.
const MaxFrontMatter = 64 << 10

// frontMatter reads the front matter's date and adds its tags to tags; it
// returns the date (zero if none) and the other keys' scalar values.
func frontMatter(front string, tags map[string]bool) (date time.Time, values []string) {
	if len(front) > MaxFrontMatter {
		return time.Time{}, nil
	}
	var doc yaml.Node
	if err := unmarshalYAML(front, &doc); err != nil || len(doc.Content) == 0 {
		return time.Time{}, nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return time.Time{}, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Kind != yaml.ScalarNode {
			continue
		}
		switch k.Value {
		case "tags":
			for _, t := range tagEntries(v) {
				addTag(tags, strings.TrimPrefix(t, "#"))
			}
		case "date":
			if v.Kind == yaml.ScalarNode {
				if d, ok := parseDate(v.Value); ok {
					date = d
				}
			}
		default:
			if v.Kind != yaml.ScalarNode || v.Tag == "!!null" || strings.TrimSpace(v.Value) == "" {
				continue
			}
			values = append(values, v.Value)
			addTag(tags, k.Value+":"+v.Value)
		}
	}
	return date, values
}

// unmarshalYAML parses s into doc, turning a panic of the YAML parser on
// hostile input into an error: content is never trusted.
func unmarshalYAML(s string, doc *yaml.Node) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("yaml: %v", r)
		}
	}()
	return yaml.Unmarshal([]byte(s), doc)
}

// tagEntries lists the entries of a `tags:` value.
func tagEntries(v *yaml.Node) []string {
	switch v.Kind {
	case yaml.SequenceNode:
		var out []string
		for _, e := range v.Content {
			if e.Kind == yaml.ScalarNode {
				out = append(out, e.Value)
			}
		}
		return out
	case yaml.ScalarNode:
		return strings.FieldsFunc(v.Value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	}
	return nil
}

// addTag adds raw to tags when it is a valid, non-system tag.
func addTag(tags map[string]bool, raw string) {
	t, err := tag.Normalize(raw)
	if err != nil || tag.IsSystem(t) {
		return
	}
	tags[t] = true
}

var dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"}

// parseDate parses a front matter date, in UTC.
func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, l := range dateLayouts {
		if d, err := time.Parse(l, s); err == nil && d.Year() > 0 {
			return d.UTC(), true
		}
	}
	return time.Time{}, false
}

// hashtags adds the body's hashtags to tags, skipping fenced code blocks,
// heading markers and inline code.
func hashtags(body string, tags map[string]bool) {
	var fence byte // the open fence's character, 0 outside a fence
	var fenceLen int
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimRight(line, "\r")
		t := strings.TrimLeft(line, " ")
		indented := len(line)-len(t) > 3
		if fence != 0 {
			if !indented && run(t, fence) >= fenceLen && strings.TrimSpace(t[run(t, fence):]) == "" {
				fence = 0
			}
			continue
		}
		if !indented && len(t) > 0 && (t[0] == '`' || t[0] == '~') {
			if n := run(t, t[0]); n >= 3 && (t[0] == '~' || !strings.Contains(t[n:], "`")) {
				fence, fenceLen = t[0], n
				continue
			}
		}
		if !indented {
			if n := run(t, '#'); n >= 1 && n <= 6 && (len(t) == n || t[n] == ' ' || t[n] == '\t') {
				t = t[n:] // a heading: its marker is no tag, its text may hold some
			}
		}
		lineHashtags(t, tags)
	}
}

// run is the length of the run of c opening s.
func run(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// lineHashtags adds the hashtags of one line, outside inline code spans.
func lineHashtags(s string, tags map[string]bool) {
	prev := ' '
	for i := 0; i < len(s); {
		switch s[i] {
		case '`':
			n := run(s[i:], '`')
			if end := closingTicks(s[i+n:], n); end >= 0 {
				i += n + end + n
			} else {
				i += n
			}
			prev = '`'
			continue
		case '#':
			if unicode.IsSpace(prev) || strings.ContainsRune("([{\"'", prev) {
				j := i + 1
				letter := false
				for j < len(s) {
					r, size := utf8.DecodeRuneInString(s[j:])
					if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/') {
						break
					}
					letter = letter || unicode.IsLetter(r)
					j += size
				}
				if letter {
					addTag(tags, s[i+1:j])
				}
				prev, i = '#', j
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		prev, i = r, i+size
	}
}

// closingTicks returns the offset in s of a run of exactly n backticks,
// or -1.
func closingTicks(s string, n int) int {
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		m := run(s[i:], '`')
		if m == n {
			return i
		}
		i += m
	}
	return -1
}
