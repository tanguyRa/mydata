package store

// Import puts every regular file under a folder tree as an item
// (`mydata import <dir>`, ticket M1-15). Each file is tagged with the
// system tags `import/<relative dir path>` (ADR-0003) and `source:import`,
// and its mtime is its event date. A file at the root of the folder gets
// the bare `import` tag: the root's own name is not part of the tags, so
// `tag:import/docs` names the same folder whatever the root is called, and
// files from different roots share the tags of their relative folders.
//
// Re-running is safe: the idempotence key is the file's path relative to
// the root plus the root's identity, its absolute path with symlinks
// resolved (so `tree`, `./tree/` and `/abs/tree` are one root). The key is
// logged in the item.create op (item.Origin), so it survives a rebuild of
// the model from the log. Same path and content: skipped. Same path,
// changed content: a new version of the same item. A file gone from disk:
// nothing happens (import never deletes). The file on disk is the
// reference: the comparison is with the item's current version, so after
// a version added by other means (`put --item`, `edit`) the next import
// adds the file's content back as a new version (nothing is lost: the
// other version stays in the history). Symlinks and special files are
// ignored; hidden files and folders (a name starting with `.`) too, unless
// ImportOptions.Hidden. Ignored entries are not counted in the report.
//
// The model is rebuilt once per import, and operations are appended in
// batches of importBatch (one write and sync each), so an import costs
// one pass over the tree rather than a log read per file. A crash keeps
// the batches already appended; re-running resumes.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// importBatch is the number of operations appended to the log at once.
const importBatch = 500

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
// comment). A root that is missing, unreadable or not a directory is an
// error wrapping ErrImportRoot; a failure on one file is reported in
// ImportReport.Errors and does not stop the import.
func (s *Store) Import(root string, opts ImportOptions) (ImportReport, error) {
	r := ImportReport{Errors: []ImportError{}}
	root, err := importRoot(root)
	if err != nil {
		return r, err
	}
	m, err := s.model()
	if err != nil {
		return r, err
	}
	imported := map[string]item.Item{} // by relative path
	for _, it := range m.Items() {
		if it.Origin != nil && it.Origin.Root == root {
			imported[it.Origin.Path] = it
		}
	}

	var pending []oplog.Op
	flush := func() error {
		_, err := s.log.AppendAll(pending)
		pending = pending[:0]
		return err
	}
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if p == root {
			if err != nil { // an unreadable root fails the import
				return fmt.Errorf("%w %s: %v", ErrImportRoot, root, err)
			}
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		// Skip hidden entries before looking at errors: an unreadable
		// hidden folder is ignored, not reported.
		if !opts.Hidden && strings.HasPrefix(path.Base(rel), ".") {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err != nil {
			r.Errors = append(r.Errors, ImportError{Path: rel, Message: err.Error()})
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() { // directories, symlinks, special files
			return nil
		}
		op, outcome, err := s.importFile(p, root, rel, imported)
		if err != nil {
			r.Errors = append(r.Errors, ImportError{Path: rel, Message: err.Error()})
			return nil
		}
		switch outcome {
		case importAdded:
			r.Added++
		case importUpdated:
			r.Updated++
		default:
			r.Skipped++
			return nil
		}
		pending = append(pending, op)
		if len(pending) >= importBatch {
			return flush()
		}
		return nil
	})
	if walkErr != nil {
		return r, walkErr
	}
	return r, flush()
}

// ErrImportRoot is returned by Import for a root that is missing,
// unreadable or not a directory.
var ErrImportRoot = errors.New("cannot import")

// importRoot resolves root to its identity: an absolute path with
// symlinks resolved. It must be a directory.
func importRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	var info fs.FileInfo
	if err == nil {
		info, err = os.Stat(abs)
	}
	if err != nil {
		return "", fmt.Errorf("%w %s: %v", ErrImportRoot, root, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w %s: not a directory", ErrImportRoot, root)
	}
	return abs, nil
}

type importOutcome int

const (
	importSkipped importOutcome = iota
	importAdded
	importUpdated
)

// importFile stores the content of the file at p (rel from root) and
// returns the operation to log: an item.create for a new path, an
// item.version for a known path whose content changed, none (skipped) for
// unchanged content.
func (s *Store) importFile(p, root, rel string, imported map[string]item.Item) (oplog.Op, importOutcome, error) {
	f, err := os.Open(p)
	if err != nil {
		return oplog.Op{}, 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return oplog.Op{}, 0, err
	}
	if !info.Mode().IsRegular() { // replaced since the walk listed it
		return oplog.Op{}, 0, fmt.Errorf("not a regular file")
	}
	if it, ok := imported[rel]; ok {
		// The same content path as put and version, so a new version gets
		// what its content declares and a CSV's table.
		v, err := s.storeVersion(f, it.ContentType)
		if err != nil {
			return oplog.Op{}, 0, err
		}
		if it.Current().SameContent(v) {
			return oplog.Op{}, importSkipped, nil
		}
		op, err := item.VersionOp(it.ID, v)
		return op, importUpdated, err
	}
	name := path.Base(rel)
	op, err := s.createOp(f, PutInput{Name: name, ModTime: info.ModTime(), FileName: name, Source: tag.SourceImport},
		[]string{tag.Import(path.Dir(rel))}, &item.Origin{Root: root, Path: rel})
	return op, importAdded, err
}
