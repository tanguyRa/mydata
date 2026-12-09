package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/tanguy/mydata/backend/internal/index"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/query"
	"github.com/tanguy/mydata/backend/internal/store"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// tagError maps the tag and index errors to their codes.
func tagError(err error, id string) error {
	switch {
	case errors.Is(err, tag.ErrInvalid):
		return newError(codeInvalidTag, "%v", err)
	case errors.Is(err, tag.ErrSystem):
		return newError(codeSystemTag, "%v", err)
	case errors.Is(err, tag.ErrDerived):
		return newError(codeDerivedTag, "%v", err)
	case errors.Is(err, index.ErrInvalidTerm):
		return newError(codeInvalidTerm, "%v", err)
	}
	return itemError(err, id)
}

// tag, untag

// tagResult is the item after a tag or untag; human mode prints its tags.
type tagResult struct{ itemResult }

func (r tagResult) human(w io.Writer) {
	fmt.Fprintf(w, "%s tags: %s\n", r.ID, strings.Join(r.Tags, " "))
}

func runTag(e *env, args []string) (result, error) {
	return changeTags(e, "tag", args, (*store.Store).Tag)
}

func runUntag(e *env, args []string) (result, error) {
	return changeTags(e, "untag", args, (*store.Store).Untag)
}

func changeTags(e *env, name string, args []string, change func(*store.Store, string, []string) (item.Item, error)) (result, error) {
	pos, err := parseFlags(flags(name), args, 2, math.MaxInt)
	if err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	it, err := change(s, pos[0], pos[1:])
	if err != nil {
		return nil, tagError(err, pos[0])
	}
	return tagResult{newItemResult(it)}, nil
}

// find

type findEntry struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Tags []string `json:"tags"`
	// Snippet is a short line of the item's text around the match of the
	// filter's words and phrases; absent when there is none.
	Snippet string `json:"snippet,omitempty"`
}

// findResult is a JSON array; human mode prints one line per item: ID,
// name, user tags and snippet, tab-aligned.
type findResult []findEntry

func (r findResult) human(w io.Writer) {
	rows := make([][]string, 0, len(r))
	for _, f := range r {
		rows = append(rows, []string{f.ID, f.Name, strings.Join(f.Tags, " "), f.Snippet})
	}
	writeTable(w, rows)
}

// writeTable prints rows as space-aligned columns, without trailing
// spaces when a row's last cells are empty.
func writeTable(w io.Writer, rows [][]string) {
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	tw.Flush()
	for _, line := range strings.SplitAfter(buf.String(), "\n") {
		if line != "" {
			fmt.Fprintln(w, strings.TrimRight(line, " \n"))
		}
	}
}

// runFind joins its arguments with spaces and parses them as one filter
// (docs/filter-language.md). It takes no flags, so that a leading `-tag:x`
// is a negated term.
func runFind(e *env, args []string) (result, error) {
	if len(args) == 0 {
		return nil, usageError("find: missing filter (see `mydata help`)")
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	hits, err := s.Search(strings.Join(args, " "))
	var qe *query.Error
	if errors.As(err, &qe) {
		return nil, &Error{Code: codeBadFilter, Message: qe.Error(), Position: &qe.Pos, exit: exitError}
	}
	if err != nil {
		return nil, tagError(err, "")
	}
	r := findResult{}
	for _, h := range hits {
		r = append(r, findEntry{ID: h.Item.ID, Name: h.Item.Name, Tags: nonNil(h.Item.Tags), Snippet: h.Snippet})
	}
	return r, nil
}

// tags

type tagsEntry struct {
	Tag    string `json:"tag"`
	Count  int    `json:"count"`
	System bool   `json:"system"`
}

// tagsResult is a JSON array; human mode prints one line per tag with its
// count, system tags marked "(system)".
type tagsResult []tagsEntry

func (r tagsResult) human(w io.Writer) {
	rows := make([][]string, 0, len(r))
	for _, t := range r {
		mark := ""
		if t.System {
			mark = "(system)"
		}
		rows = append(rows, []string{t.Tag, strconv.Itoa(t.Count), mark})
	}
	writeTable(w, rows)
}

func runTags(e *env, args []string) (result, error) {
	if _, err := parseFlags(flags("tags"), args, 0, 0); err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	tags, err := s.Tags()
	if err != nil {
		return nil, err
	}
	r := tagsResult{}
	for _, t := range tags {
		r = append(r, tagsEntry{Tag: t.Tag, Count: t.Count, System: t.System})
	}
	return r, nil
}
