package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tanguy/mydata/backend/internal/query"
	"github.com/tanguy/mydata/backend/internal/store"
)

// queryError maps the errors of parsing and resolving a filter to their
// codes: bad_filter (with its position), not_found for an unknown
// `@name`, filter_cycle, then the tag and index errors.
func queryError(err error) error {
	var qe *query.Error
	switch {
	case errors.As(err, &qe):
		return &Error{Code: codeBadFilter, Message: qe.Error(), Position: &qe.Pos, exit: exitError}
	case errors.Is(err, store.ErrFilterNotFound):
		return newError(codeNotFound, "%v", err)
	case errors.Is(err, store.ErrFilterCycle):
		return newError(codeFilterCycle, "%v", err)
	case errors.Is(err, store.ErrInvalidFilterName):
		return newError(codeInvalidFilterName, "%v", err)
	}
	return tagError(err, "")
}

// filter save | list | rm

type filterResult store.SavedFilter

func (r filterResult) human(w io.Writer) {
	fmt.Fprintf(w, "@%s: %s\n", r.Name, r.Filter)
}

// filterListResult is a JSON array of {name, filter}; human mode prints
// one line per filter: its name and the filter, aligned.
type filterListResult []store.SavedFilter

func (r filterListResult) human(w io.Writer) {
	rows := make([][]string, 0, len(r))
	for _, f := range r {
		rows = append(rows, []string{f.Name, f.Filter})
	}
	writeTable(w, rows)
}

const filterUsage = "filter: want `filter save <name> <filter>...`, `filter list` or `filter rm <name>`"

func runFilter(e *env, args []string) (result, error) {
	if len(args) == 0 {
		return nil, usageError(filterUsage)
	}
	switch args[0] {
	case "save":
		return runFilterSave(e, args[1:])
	case "list":
		if _, err := parseFlags(flags("filter list"), args[1:], 0, 0); err != nil {
			return nil, err
		}
		s, err := e.openStore()
		if err != nil {
			return nil, err
		}
		fs, err := s.Filters()
		if err != nil {
			return nil, err
		}
		return filterListResult(fs), nil
	case "rm":
		pos, err := parseFlags(flags("filter rm"), args[1:], 1, 1)
		if err != nil {
			return nil, err
		}
		s, err := e.openStore()
		if err != nil {
			return nil, err
		}
		f, err := s.RemoveFilter(pos[0])
		if err != nil {
			return nil, queryError(err)
		}
		return filterResult(f), nil
	}
	return nil, usageError("%s (got %q)", filterUsage, args[0])
}

// runFilterSave joins the arguments after the name with spaces, like find,
// and takes no flags, so that a leading `-tag:x` is a negated term.
func runFilterSave(e *env, args []string) (result, error) {
	if len(args) < 2 {
		return nil, usageError("filter save: want a name and a filter (see `mydata help`)")
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	f, err := s.SaveFilter(args[0], strings.Join(args[1:], " "))
	if err != nil {
		return nil, queryError(err)
	}
	return filterResult(f), nil
}

// tag-rename

// tagRenameResult reports a rename: the number of items changed, the
// number still carrying the old tag as a derived tag (not renamed: their
// content declares it) and the names of the saved filters rewritten.
type tagRenameResult struct {
	Old     string   `json:"old"`
	New     string   `json:"new"`
	Items   int      `json:"items"`
	Derived int      `json:"derived"`
	Filters []string `json:"filters"`
}

func (r tagRenameResult) human(w io.Writer) {
	fmt.Fprintf(w, "Renamed %s to %s on %d item(s)\n", r.Old, r.New, r.Items)
	if r.Derived > 0 {
		fmt.Fprintf(w, "%d item(s) keep %s as a derived tag: edit their content to rename it\n", r.Derived, r.Old)
	}
	if len(r.Filters) > 0 {
		fmt.Fprintf(w, "Rewrote saved filters: %s\n", strings.Join(r.Filters, " "))
	}
}

func runTagRename(e *env, args []string) (result, error) {
	pos, err := parseFlags(flags("tag-rename"), args, 2, 2)
	if err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	r, err := s.RenameTag(pos[0], pos[1])
	if err != nil {
		return nil, tagError(err, "")
	}
	return tagRenameResult{Old: r.Old, New: r.New, Items: len(r.Items), Derived: len(r.Derived), Filters: r.Filters}, nil
}
