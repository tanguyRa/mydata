package store

import "errors"

// TODO(M1-06): tag rename and merge. Stub from the RED phase; see
// tagrename_test.go.

// TagRename reports what RenameTag changed.
type TagRename struct {
	Old string `json:"old"`
	New string `json:"new"`
	// Items are the IDs of the items whose tags changed, sorted.
	Items []string `json:"items"`
	// Filters are the names of the saved filters rewritten to use the new
	// tag, sorted.
	Filters []string `json:"filters"`
}

// RenameTag renames the user tag old, and every tag below it, to new on
// every item (`work` → `job` turns `work/clientA` into `job/clientA`); if
// new already exists the tags merge. Each changed item gets its own
// untag/tag operations, so the rename replicates as ordinary tag changes.
// Saved filters mentioning old are rewritten to use new. Either tag being a
// system tag is an error wrapping tag.ErrSystem; a malformed one wraps
// tag.ErrInvalid.
func (s *Store) RenameTag(old, new string) (TagRename, error) {
	return TagRename{}, errors.New("RenameTag: not implemented")
}
