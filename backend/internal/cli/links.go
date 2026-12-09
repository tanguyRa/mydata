package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
)

// link, unlink

// linkResult is the link added or removed.
type linkResult struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
	verb string
}

func (r linkResult) human(w io.Writer) {
	fmt.Fprintf(w, "%s %s -> %s (%s)\n", r.verb, r.From, r.To, r.Type)
}

func runLink(e *env, args []string) (result, error) {
	return changeLink(e, "link", "Linked", args, (*store.Store).Link)
}

func runUnlink(e *env, args []string) (result, error) {
	return changeLink(e, "unlink", "Unlinked", args, func(s *store.Store, from, to, typ string) (item.Link, error) {
		if err := s.Unlink(from, to, typ); err != nil {
			return item.Link{}, err
		}
		return item.Link{From: from, To: to, Type: strings.TrimSpace(typ)}, nil
	})
}

func changeLink(e *env, name, verb string, args []string, change func(*store.Store, string, string, string) (item.Link, error)) (result, error) {
	fs := flags(name)
	typ := fs.String("type", item.LinkReferences, "link type")
	pos, err := parseFlags(fs, args, 2, 2)
	if err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	l, err := change(s, pos[0], pos[1], *typ)
	if err != nil {
		return nil, linkError(err)
	}
	return linkResult{From: l.From, To: l.To, Type: l.Type, verb: verb}, nil
}

// linkError maps the link type and not-found errors to their codes.
func linkError(err error) error {
	switch {
	case errors.Is(err, item.ErrInvalidLinkType):
		return newError(codeInvalidLinkType, "%v", err)
	case errors.Is(err, store.ErrNotFound):
		return newError(codeNotFound, "%v", err)
	}
	return err
}

// show's links block

// linkEntry is a link as show lists it: the other item and the type.
type linkEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type linksBlock struct {
	Outgoing []linkEntry `json:"outgoing"`
	Incoming []linkEntry `json:"incoming"`
}

// showResult is an item's metadata with its links, named.
type showResult struct {
	itemResult
	Links linksBlock `json:"links"`
}

func newShowResult(s *store.Store, it item.Item) (showResult, error) {
	var ids []string
	for _, l := range it.LinksOut {
		ids = append(ids, l.To)
	}
	for _, l := range it.LinksIn {
		ids = append(ids, l.From)
	}
	names, err := s.Names(ids)
	if err != nil {
		return showResult{}, err
	}
	r := showResult{itemResult: newItemResult(it), Links: linksBlock{Outgoing: []linkEntry{}, Incoming: []linkEntry{}}}
	for _, l := range it.LinksOut {
		r.Links.Outgoing = append(r.Links.Outgoing, linkEntry{ID: l.To, Name: names[l.To], Type: l.Type})
	}
	for _, l := range it.LinksIn {
		r.Links.Incoming = append(r.Links.Incoming, linkEntry{ID: l.From, Name: names[l.From], Type: l.Type})
	}
	return r, nil
}

func (r showResult) human(w io.Writer) {
	r.itemResult.human(w)
	for _, l := range r.Links.Outgoing {
		fmt.Fprintf(w, "Links to:     %s  %s  (%s)\n", l.ID, l.Name, l.Type)
	}
	for _, l := range r.Links.Incoming {
		fmt.Fprintf(w, "Linked from:  %s  %s  (%s)\n", l.ID, l.Name, l.Type)
	}
}
