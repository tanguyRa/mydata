package store

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/query"
	"github.com/tanguy/mydata/backend/internal/tag"
)

// TagRename reports what RenameTag changed.
type TagRename struct {
	Old string `json:"old"`
	New string `json:"new"`
	// Items are the IDs of the items whose tags changed, sorted.
	Items []string `json:"items"`
	// Derived are the IDs of the items that still carry old, or a tag below
	// it, as a derived tag (declared by their content: rename it there),
	// sorted.
	Derived []string `json:"derived"`
	// Filters are the names of the saved filters rewritten to use the new
	// tag, sorted.
	Filters []string `json:"filters"`
}

// RenameTag renames the user tag old, and every tag below it, to new on
// every item (`work` → `job` turns `work/clientA` into `job/clientA`); if
// new already exists the tags merge. Each changed item gets its own
// untag/tag operations, so the rename replicates as ordinary tag changes:
// an item tagged old concurrently on another device keeps old.
//
// Saved filters mentioning old or a tag below it (`tag:work/clientA`,
// `client:acme`) are rewritten to use new, and saved again in canonical
// form (query.String), so they keep matching the same items. Filters on a
// parent of old (`tag:work` when renaming `work/clientA`) are left as they
// are. Either tag being a system tag is an error wrapping tag.ErrSystem; a
// malformed one, or new being old or below it, wraps tag.ErrInvalid.
//
// Only user tags are renamed: derived tags follow the content that
// declares them (a Markdown #hashtag, front matter), so an item carrying
// old as a derived tag keeps it, gets no user tag for it, and is listed in
// TagRename.Derived. A saved filter is still rewritten, so it no longer
// matches such items until their content is edited.
func (s *Store) RenameTag(old, new string) (TagRename, error) {
	var err error
	if old, err = tag.Normalize(old); err != nil {
		return TagRename{}, err
	}
	if new, err = tag.Normalize(new); err != nil {
		return TagRename{}, err
	}
	for _, t := range []string{old, new} {
		if tag.IsSystem(t) {
			return TagRename{}, fmt.Errorf("%w: %s", tag.ErrSystem, t)
		}
	}
	if new == old || strings.HasPrefix(new, old+"/") {
		return TagRename{}, fmt.Errorf("%w: cannot rename %s to %s, itself or a tag below it", tag.ErrInvalid, old, new)
	}
	r := renamer{old: old, new: new}
	m, err := s.model()
	if err != nil {
		return TagRename{}, err
	}
	res := TagRename{Old: old, New: new, Items: []string{}, Derived: []string{}, Filters: []string{}}
	for _, it := range m.Items() {
		changed, err := s.renameItemTags(it, r)
		if err != nil {
			return TagRename{}, err
		}
		if changed {
			res.Items = append(res.Items, it.ID)
		}
		if slices.ContainsFunc(it.DerivedTags, func(t string) bool { _, ok := r.rename(t); return ok }) {
			res.Derived = append(res.Derived, it.ID)
		}
	}
	sort.Strings(res.Items)
	sort.Strings(res.Derived)

	filters, err := s.Filters()
	if err != nil {
		return TagRename{}, err
	}
	for _, f := range filters { // sorted by name
		e, err := query.Parse(f.Filter)
		if err != nil {
			continue // replicated from elsewhere; leave it for its owner to fix
		}
		e, changed := r.rewrite(e)
		if !changed {
			continue
		}
		if err := s.appendFilterOp(KindFilterSave, SavedFilter{Name: f.Name, Filter: query.String(e)}); err != nil {
			return TagRename{}, err
		}
		res.Filters = append(res.Filters, f.Name)
	}
	return res, nil
}

// renameItemTags appends the untag and tag operations renaming the tags of
// it, if any, and reports whether it changed.
func (s *Store) renameItemTags(it item.Item, r renamer) (bool, error) {
	carried := map[string]bool{}
	for _, t := range it.Tags {
		carried[t] = true
	}
	var removed, added []string
	for _, t := range it.Tags {
		if n, ok := r.rename(t); ok {
			removed = append(removed, t)
			added = append(added, n)
		}
	}
	if len(removed) == 0 {
		return false, nil
	}
	gone := map[string]bool{}
	for _, t := range removed {
		gone[t] = true
	}
	// The untag goes first, so a new tag that is also an old one (renaming
	// `a/b` to `a` turns `a/b/b` into `a/b`) ends up carried.
	var tags []string
	for _, n := range added {
		if (!carried[n] || gone[n]) && !slices.Contains(tags, n) {
			tags = append(tags, n)
		}
	}
	op, err := item.UntagOp(it.ID, removed)
	if err != nil {
		return false, err
	}
	if _, err := s.log.Append(op); err != nil {
		return false, err
	}
	if len(tags) > 0 {
		if op, err = item.TagOp(it.ID, tags); err != nil {
			return false, err
		}
		if _, err := s.log.Append(op); err != nil {
			return false, err
		}
	}
	return true, nil
}

// renamer maps normalised tags from old (and below) to new.
type renamer struct{ old, new string }

// rename returns the new name of t, and whether t is old or below it.
func (r renamer) rename(t string) (string, bool) {
	if t == r.old || strings.HasPrefix(t, r.old+"/") {
		return r.new + t[len(r.old):], true
	}
	return t, false
}

// rewrite returns e with its tag terms renamed, and whether any was.
// `tag:<path>` stays a `tag:` term; an exact `key:value` term stays one if
// the new tag has a key, else it becomes `tag:<new>`.
func (r renamer) rewrite(e query.Expr) (query.Expr, bool) {
	switch e := e.(type) {
	case query.And:
		out, changed := r.rewriteList(e)
		return query.And(out), changed
	case query.Or:
		out, changed := r.rewriteList(e)
		return query.Or(out), changed
	case query.Not:
		x, changed := r.rewrite(e.X)
		return query.Not{X: x}, changed
	case query.Term:
		if e.Key == tag.KeyTag {
			p, err := tag.Normalize(e.Value)
			if err != nil {
				return e, false
			}
			n, ok := r.rename(p)
			if !ok {
				return e, false
			}
			return query.Term{Key: tag.KeyTag, Value: n}, true
		}
		t, err := tag.Normalize(e.Key + ":" + e.Value)
		if err != nil { // a reserved key (links), or not a tag
			return e, false
		}
		n, ok := r.rename(t)
		if !ok {
			return e, false
		}
		if k, v, ok := strings.Cut(n, ":"); ok {
			return query.Term{Key: k, Value: v}, true
		}
		return query.Term{Key: tag.KeyTag, Value: n}, true
	}
	return e, false
}

func (r renamer) rewriteList(es []query.Expr) ([]query.Expr, bool) {
	out := make([]query.Expr, len(es))
	changed := false
	for i, x := range es {
		var c bool
		out[i], c = r.rewrite(x)
		changed = changed || c
	}
	return out, changed
}
