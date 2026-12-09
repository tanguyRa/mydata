// Package tag defines tags (ADR-0003): their forms, normalisation and the
// system tags mydata derives on put.
//
// Forms: hierarchical (`work/clientA`, segments separated by `/`) and
// `key:value` (`client:acme`, split at the first `:`). The two combine: a
// value may itself be a path (`import:photos/2024`).
//
// Normalisation (Normalize):
//   - surrounding whitespace is trimmed;
//   - leading and trailing `/` are removed and runs of `/` collapse to one;
//   - case is kept as written: tags match exactly, so `Work` and `work` are
//     different tags;
//   - any other valid UTF-8 character is allowed (letters, digits,
//     punctuation) except whitespace and control characters;
//   - a tag empty after normalisation, or with an empty key (`:acme`) or
//     value (`client:`) is invalid;
//   - the keys of filter terms with their own meaning are reserved, so no
//     tag is unfindable: `tag` (`tag:<path>` is the hierarchical tag term),
//     `date` (the event date term), the link terms `linked`, `links-to`
//     and `linked-from`, and the CSV table terms `column` and `rows`.
//
// System tags are derived on put and kept apart from user tags: `type:`
// (text, markdown, csv, pdf, image, binary), `ext:` (the file's lowercased
// extension), `source:` (cli, import) and, for an imported file, the
// hierarchical `import/<relative dir path>` (`import` alone for a file at
// the root of the imported folder; see Import). A user cannot add or remove
// a tag in these namespaces.
package tag

import (
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrInvalid is returned for a malformed tag.
	ErrInvalid = errors.New("invalid tag")
	// ErrSystem is returned when a user tries to add or remove a system tag.
	ErrSystem = errors.New("system tags cannot be added or removed")
	// ErrDerived is returned when a user tries to remove a tag the item only
	// carries because its content declares it (a derived tag).
	ErrDerived = errors.New("derived tags cannot be removed: edit the content instead")
)

// Source values for the `source:` system tag.
const (
	SourceCLI    = "cli"
	SourceImport = "import"
)

// ImportRoot is the root of the hierarchical `import/<path>` system tags
// carried by imported files (ADR-0003).
const ImportRoot = "import"

// System tag keys.
const (
	KeyType   = "type"
	KeyExt    = "ext"
	KeySource = "source"
)

// KeyTag is the reserved key of the hierarchical find term `tag:<path>`.
const KeyTag = "tag"

// reserved holds the keys a tag cannot have: filter terms with these keys
// mean something else (packages query and index), so such a tag could not
// be found.
var reserved = map[string]bool{
	KeyTag:        true,
	"date":        true,
	"linked":      true,
	"links-to":    true,
	"linked-from": true,
	"column":      true,
	"rows":        true,
}

// Normalize returns the canonical form of a user-supplied tag, or an error
// wrapping ErrInvalid.
func Normalize(raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if !utf8.ValidString(t) {
		return "", fmt.Errorf("%w %q: not valid UTF-8", ErrInvalid, raw)
	}
	for _, r := range t {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", fmt.Errorf("%w %q: no whitespace or control characters allowed", ErrInvalid, raw)
		}
	}
	segs := strings.Split(t, "/")
	kept := segs[:0]
	for _, s := range segs {
		if s != "" {
			kept = append(kept, s)
		}
	}
	t = strings.Join(kept, "/")
	if t == "" {
		return "", fmt.Errorf("%w %q: empty", ErrInvalid, raw)
	}
	if key, value, ok := strings.Cut(t, ":"); ok {
		if key == "" || value == "" {
			return "", fmt.Errorf("%w %q: empty key or value", ErrInvalid, raw)
		}
		if reserved[key] {
			return "", fmt.Errorf("%w %q: the key %q is reserved for find terms", ErrInvalid, raw, key)
		}
	}
	return t, nil
}

// IsSystem reports whether t is in a system namespace (`type:`, `ext:`,
// `source:`, `import` and below).
func IsSystem(t string) bool {
	if t == ImportRoot || strings.HasPrefix(t, ImportRoot+"/") {
		return true
	}
	key, _, ok := strings.Cut(t, ":")
	return ok && (key == KeyType || key == KeyExt || key == KeySource)
}

// Import is the `import/<dir>` system tag of a file imported from dir, its
// `/`-separated directory relative to the import root (`.` or empty for
// the root itself, which gives the bare `import` tag). Characters a tag
// cannot hold (whitespace, control characters) become `_`, so every
// folder gets a findable tag.
func Import(dir string) string {
	dir = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == utf8.RuneError {
			return '_'
		}
		return r
	}, strings.ToValidUTF8(dir, "_"))
	if dir == "." || dir == "" {
		return ImportRoot
	}
	if t, err := Normalize(ImportRoot + "/" + dir); err == nil {
		return t
	}
	return ImportRoot
}

// System returns the system tags derived on put for a file named fileName
// with the given content type, from source (empty: no `source:` tag),
// sorted.
func System(fileName, contentType, source string) []string {
	tags := []string{KeyType + ":" + kind(contentType)}
	if ext := Ext(fileName); ext != "" {
		// An extension that would make a malformed tag (`a.b c`) gets none.
		if t, err := Normalize(KeyExt + ":" + ext); err == nil {
			tags = append(tags, t)
		}
	}
	if source != "" {
		tags = append(tags, KeySource+":"+source)
	}
	sort.Strings(tags)
	return tags
}

// Ext is the lowercased extension of fileName without its dot; empty when
// it has none (a leading dot, as in `.bashrc`, starts no extension).
func Ext(fileName string) string {
	base := strings.TrimLeft(filepath.Base(fileName), ".")
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(base), "."))
}

// kind maps a content type to the value of the `type:` system tag.
func kind(contentType string) string {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt = strings.ToLower(strings.TrimSpace(contentType))
	}
	switch {
	case mt == "text/markdown":
		return "markdown"
	case mt == "text/csv":
		return "csv"
	case mt == "application/pdf":
		return "pdf"
	case strings.HasPrefix(mt, "image/"):
		return "image"
	case strings.HasPrefix(mt, "text/"):
		return "text"
	}
	return "binary"
}
