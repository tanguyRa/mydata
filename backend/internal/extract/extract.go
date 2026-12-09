// Package extract is the Extractors module (PRD): it derives the searchable
// text of an item's content, by content type, for the index.
//
// Extractors so far:
//   - text/plain: the content as text. UTF-8 (a leading BOM dropped); UTF-16
//     with a BOM; anything else that is not valid UTF-8 is read as
//     Windows-1252 (a superset of Latin-1), so the text is always valid
//     UTF-8.
//
// Other content types (binary, images, PDFs, ...) have no text and are
// indexed by metadata only.
//
// Size cap: content larger than MaxSize is not text-indexed (its metadata
// still is), so a huge log or dump does not bloat the index or slow every
// rebuild.
package extract

// MaxSize is the largest content, in bytes, whose text is indexed.
const MaxSize = 1 << 20

// Text returns the searchable text of content of the given content type
// (as stored on the item, parameters included), and false when that type
// has no extractor or content is larger than MaxSize. The text is valid
// UTF-8.
func Text(contentType string, content []byte) (string, bool) {
	// RED stub: no extractor yet.
	return "", false
}
