// Package extract is the Extractors module (PRD): it derives the searchable
// text of an item's content, by content type, for the index.
//
// Extractors so far:
//   - text/plain: the content as text. UTF-8 (a leading BOM dropped); UTF-16
//     with a BOM; anything else that is not valid UTF-8 is read as
//     Windows-1252 (a superset of Latin-1), so the text is always valid
//     UTF-8.
//   - text/markdown: the body as text, plus derived tags and an event date
//     from the YAML front matter and the body's #hashtags (markdown.go).
//   - text/csv: the content as text, decoded like text/plain, so cell
//     values are searchable (even when the CSV does not parse). CSV also
//     derives a CSV's Table (delimiter, header, row count), which the
//     store records on the version.
//
// Other content types (binary, images, PDFs, ...) have no text and are
// indexed by metadata only.
//
// Size cap: content larger than MaxSize (1 MiB) is not text-indexed (its
// metadata still is), so a huge log or dump does not bloat the index or
// slow every rebuild.
package extract

import (
	"mime"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// MaxSize is the largest content, in bytes, whose text is indexed.
const MaxSize = 1 << 20

// Has reports whether content of the given content type and size has an
// extractor, so a caller can skip reading content that has no text.
func Has(contentType string, size int64) bool {
	return size <= MaxSize && extractors[mediaType(contentType)] != nil
}

// Declares reports whether content of the given content type may declare
// metadata that Extract derives (Content's Tags and Date: Markdown), so a
// caller buffers only such content for Extract.
func Declares(contentType string) bool {
	return mediaType(contentType) == "text/markdown"
}

// Text returns the searchable text of content of the given content type
// (as stored on the item, parameters included), and false when that type
// has no extractor or content is larger than MaxSize. The text is valid
// UTF-8. It is Extract's Text.
func Text(contentType string, content []byte) (string, bool) {
	c, ok := Extract(contentType, content)
	return c.Text, ok
}

// extractors maps a media type to its extractor.
var extractors = map[string]func([]byte) Content{
	"text/plain":    func(b []byte) Content { return Content{Text: plainText(b)} },
	"text/markdown": markdown,
	"text/csv":      func(b []byte) Content { return Content{Text: plainText(b)} },
}

func mediaType(contentType string) string {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt, _, _ = strings.Cut(contentType, ";")
		mt = strings.ToLower(strings.TrimSpace(mt))
	}
	return mt
}

// plainText decodes text by its byte order mark, else as UTF-8 when valid,
// else as Windows-1252. A declared charset is not trusted: the content
// type is sniffed, and sniffing calls most text UTF-8.
func plainText(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf:
		return strings.ToValidUTF8(string(b[3:]), "�")
	case len(b) >= 2 && b[0] == 0xff && b[1] == 0xfe:
		return utf16Text(b[2:], func(p []byte) uint16 { return uint16(p[0]) | uint16(p[1])<<8 })
	case len(b) >= 2 && b[0] == 0xfe && b[1] == 0xff:
		return utf16Text(b[2:], func(p []byte) uint16 { return uint16(p[0])<<8 | uint16(p[1]) })
	case utf8.Valid(b):
		return string(b)
	}
	return windows1252(b)
}

func utf16Text(b []byte, unit func([]byte) uint16) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, unit(b[i:i+2]))
	}
	return string(utf16.Decode(units))
}

// cp1252 maps the bytes 0x80-0x9F of Windows-1252; the 5 undefined ones are
// U+FFFD. The other bytes are Latin-1, their own code point.
var cp1252 = [32]rune{
	'€', '�', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '�', 'Ž', '�',
	'�', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '�', 'ž', 'Ÿ',
}

func windows1252(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		if c >= 0x80 && c < 0xa0 {
			sb.WriteRune(cp1252[c-0x80])
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// Content is what an extractor derives from an item's content: its
// searchable text and, for types that carry them (Markdown), the tags and
// event date the content declares.
type Content struct {
	// Text is the searchable text (valid UTF-8).
	Text string
	// Tags are the derived tags (normalised, sorted, no duplicates): they
	// are recomputed from each version's content, kept apart from user and
	// system tags, and cannot be untagged.
	Tags []string
	// Date is the event date the content declares (Markdown front matter
	// `date:`), zero when it declares none.
	Date time.Time
}

// Extract derives the Content of content of the given content type (as
// stored on the item, parameters included), and false when that type has
// no extractor or content is larger than MaxSize.
func Extract(contentType string, content []byte) (Content, bool) {
	if len(content) > MaxSize {
		return Content{}, false
	}
	x := extractors[mediaType(contentType)]
	if x == nil {
		return Content{}, false
	}
	return x(content), true
}
