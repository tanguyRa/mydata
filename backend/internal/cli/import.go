package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/tanguy/mydata/backend/internal/store"
)

// import

// importResult is the import report: counts, and the files that failed.
type importResult store.ImportReport

func (r importResult) human(w io.Writer) {
	fmt.Fprintf(w, "added: %d, updated: %d, skipped: %d, errors: %d\n", r.Added, r.Updated, r.Skipped, len(r.Errors))
	for _, e := range r.Errors {
		fmt.Fprintf(w, "  error: %s: %s\n", e.Path, e.Message)
	}
}

func runImport(e *env, args []string) (result, error) {
	fs := flags("import")
	hidden := fs.Bool("hidden", false, "import hidden files and folders too")
	pos, err := parseFlags(fs, args, 1, 1)
	if err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	r, err := s.Import(pos[0], store.ImportOptions{Hidden: *hidden})
	if errors.Is(err, store.ErrImportRoot) {
		return nil, newError(codeFileError, "%v", err)
	}
	if err != nil {
		return nil, err
	}
	return importResult(r), nil
}
