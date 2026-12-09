package store

// Import puts every regular file under a folder tree as an item
// (`mydata import <dir>`, ticket M1-15). Each file is tagged with the
// system tags `import/<relative dir path>` (ADR-0003) and `source:import`,
// and its mtime is its event date.
//
// Re-running is safe: the idempotence key is the file's path relative to
// the root plus the root's identity. Same path and content: skipped. Same
// path, changed content: a new version of the same item. A file gone from
// disk: nothing happens (import never deletes). Symlinks and special files
// are skipped; hidden files and folders (a name starting with `.`) too,
// unless ImportOptions.Hidden.

// ImportOptions configures Import.
type ImportOptions struct {
	// Hidden imports hidden files and folders too.
	Hidden bool
}

// ImportError is a file that could not be imported.
type ImportError struct {
	// Path is the file's path relative to the import root, `/`-separated.
	Path    string `json:"path"`
	Message string `json:"message"`
}

// ImportReport counts what Import did. Errors lists the files that failed;
// they do not stop the import.
type ImportReport struct {
	Added   int           `json:"added"`
	Updated int           `json:"updated"`
	Skipped int           `json:"skipped"`
	Errors  []ImportError `json:"errors"`
}

// Import walks the tree at root and imports its files (see the file
// comment). A root that is missing or not a directory is an error; a
// failure on one file is reported in ImportReport.Errors.
func (s *Store) Import(root string, opts ImportOptions) (ImportReport, error) {
	// TODO(M1-15): implement.
	return ImportReport{}, nil
}
