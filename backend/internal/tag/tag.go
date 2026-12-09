// Package tag defines tags (ADR-0003): their forms, normalisation and the
// system tags mydata derives on put.
//
// Forms: hierarchical (`work/clientA`, segments separated by `/`) and
// `key:value` (`client:acme`, split at the first `:`).
//
// TODO(M1-04): stub written in the RED phase; implement and document the
// normalisation rules here.
package tag

import "errors"

var (
	// ErrInvalid is returned for a malformed tag.
	ErrInvalid = errors.New("invalid tag")
	// ErrSystem is returned when a user tries to add or remove a system tag.
	ErrSystem = errors.New("system tags cannot be added or removed")
)

// Source values for the `source:` system tag.
const SourceCLI = "cli"

// Normalize returns the canonical form of a user-supplied tag, or an error
// wrapping ErrInvalid.
func Normalize(raw string) (string, error) {
	return raw, nil
}

// IsSystem reports whether t is in a system namespace (`type:`, `ext:`,
// `source:`).
func IsSystem(t string) bool {
	return false
}

// System returns the system tags derived on put for a file named fileName
// with the given content type, from source (empty: no `source:` tag),
// sorted.
func System(fileName, contentType, source string) []string {
	return nil
}
