package store_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
	"github.com/tanguy/mydata/backend/internal/store"
	"github.com/tanguy/mydata/backend/internal/tag"
)

func itemTags(t *testing.T, s *store.Store, id string) []string {
	t.Helper()
	it, err := s.Item(id)
	if err != nil {
		t.Fatal(err)
	}
	return sorted(it.Tags...)
}

func userTagCounts(t *testing.T, s *store.Store) map[string]int {
	t.Helper()
	tags, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, tc := range tags {
		if !tc.System {
			out[tc.Tag] = tc.Count
		}
	}
	return out
}

func TestRenameTagRenamesItsChildren(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	b := put(t, s, "b.txt", "b\n").ID
	c := put(t, s, "c.txt", "c\n").ID
	d := put(t, s, "d.txt", "d\n").ID
	mustTag(t, s, a, "work", "home")
	mustTag(t, s, b, "work/clientA", "work/clientB/x")
	mustTag(t, s, c, "workshop", "home/work")
	mustTag(t, s, d, "other")
	before := findIDs(t, s, "tag:work/clientA")

	r, err := s.RenameTag("work", "job")
	if err != nil {
		t.Fatal(err)
	}
	if r.Old != "work" || r.New != "job" {
		t.Errorf("RenameTag = %+v, want Old work, New job", r)
	}
	if want := sorted(a, b); !slices.Equal(r.Items, want) {
		t.Errorf("RenameTag Items = %q, want %q", r.Items, want)
	}
	for _, c := range []struct {
		id   string
		want []string
	}{
		{a, []string{"home", "job"}},
		{b, []string{"job/clientA", "job/clientB/x"}},
		{c, []string{"home/work", "workshop"}},
		{d, []string{"other"}},
	} {
		if got := itemTags(t, s, c.id); !slices.Equal(got, c.want) {
			t.Errorf("tags of %s = %q, want %q", c.id, got, c.want)
		}
	}
	if got := findIDs(t, s, "tag:job/clientA"); !slices.Equal(got, before) {
		t.Errorf("tag:job/clientA = %q, want %q (tag:work/clientA before)", got, before)
	}
	if got := findIDs(t, s, "tag:work"); len(got) != 0 {
		t.Errorf("tag:work = %q, want none", got)
	}
}

func TestRenameTagMergesIntoAnExistingTag(t *testing.T) {
	_, s := newStore(t)
	x := put(t, s, "x.txt", "x\n").ID
	y := put(t, s, "y.txt", "y\n").ID
	z := put(t, s, "z.txt", "z\n").ID
	mustTag(t, s, x, "receipts")
	mustTag(t, s, y, "receipt")
	mustTag(t, s, z, "receipts", "receipt", "receipts/2024")

	r, err := s.RenameTag("receipts", "receipt")
	if err != nil {
		t.Fatal(err)
	}
	if want := sorted(x, z); !slices.Equal(r.Items, want) {
		t.Errorf("RenameTag Items = %q, want %q", r.Items, want)
	}
	if got := itemTags(t, s, z); !slices.Equal(got, []string{"receipt", "receipt/2024"}) {
		t.Errorf("tags of z = %q, want [receipt receipt/2024]", got)
	}
	want := map[string]int{"receipt": 3, "receipt/2024": 1}
	if got := userTagCounts(t, s); !mapsEqual(got, want) {
		t.Errorf("user tags = %v, want %v", got, want)
	}
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func TestRenameKeyValueTag(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	mustTag(t, s, a, "client:acme", "client:acmeco")
	if _, err := s.RenameTag("client:acme", "client:globex"); err != nil {
		t.Fatal(err)
	}
	if got := itemTags(t, s, a); !slices.Equal(got, []string{"client:acmeco", "client:globex"}) {
		t.Errorf("tags = %q, want [client:acmeco client:globex]", got)
	}
}

func TestRenameTagNormalisesBothTags(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	mustTag(t, s, a, "work/clientA")
	r, err := s.RenameTag(" /work/ ", "job//")
	if err != nil {
		t.Fatal(err)
	}
	if r.Old != "work" || r.New != "job" {
		t.Errorf("RenameTag = %+v, want Old work, New job", r)
	}
	if got := itemTags(t, s, a); !slices.Equal(got, []string{"job/clientA"}) {
		t.Errorf("tags = %q, want [job/clientA]", got)
	}
}

func TestRenameTagOfAnUnusedTagChangesNothing(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	mustTag(t, s, a, "home")
	r, err := s.RenameTag("work", "job")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Items) != 0 {
		t.Errorf("Items = %q, want none", r.Items)
	}
	if got := itemTags(t, s, a); !slices.Equal(got, []string{"home"}) {
		t.Errorf("tags = %q, want [home]", got)
	}
}

func TestRenameTagRefusesSystemAndInvalidTags(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	mustTag(t, s, a, "foo")
	for _, c := range []struct {
		old, new string
		want     error
	}{
		{"type:text", "foo", tag.ErrSystem},
		{"ext:txt", "foo", tag.ErrSystem},
		{"source:cli", "bar", tag.ErrSystem},
		{"foo", "type:pdf", tag.ErrSystem},
		{"foo", "a b", tag.ErrInvalid},
		{"", "foo", tag.ErrInvalid},
		{"foo", "tag:x", tag.ErrInvalid},
	} {
		if _, err := s.RenameTag(c.old, c.new); !errors.Is(err, c.want) {
			t.Errorf("RenameTag(%q, %q): err = %v, want %v", c.old, c.new, err, c.want)
		}
	}
	it, err := s.Item(a)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(it.Tags, []string{"foo"}) || !slices.Contains(it.SystemTags, "type:text") {
		t.Errorf("item changed by a refused rename: tags %q, system %q", it.Tags, it.SystemTags)
	}
}

func TestRenameTagIntoItsOwnChildIsRefused(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	mustTag(t, s, a, "work")
	if _, err := s.RenameTag("work", "work/old"); err == nil {
		t.Error("RenameTag(work, work/old) succeeded, want an error")
	}
	if _, err := s.RenameTag("work", "work"); err == nil {
		t.Error("RenameTag(work, work) succeeded, want an error")
	}
}

// The rename is recorded as ordinary per-item tag/untag operations, so it
// replicates (M3) like any other tag change.
func TestRenameTagIsRecordedAsPerItemTagOperations(t *testing.T) {
	dir, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	b := put(t, s, "b.txt", "b\n").ID
	c := put(t, s, "c.txt", "c\n").ID
	mustTag(t, s, a, "work")
	mustTag(t, s, b, "work/clientA", "job")
	mustTag(t, s, c, "home")

	log, err := oplog.Open(filepath.Join(dir, "oplog"), fixedClock)
	if err != nil {
		t.Fatal(err)
	}
	ops, err := log.Ops()
	if err != nil {
		t.Fatal(err)
	}
	n := len(ops)
	if _, err := s.RenameTag("work", "job"); err != nil {
		t.Fatal(err)
	}
	ops, err = log.Ops()
	if err != nil {
		t.Fatal(err)
	}
	added := ops[n:]
	if len(added) == 0 {
		t.Fatal("RenameTag appended no operations")
	}
	touched := map[string]bool{}
	for _, op := range added {
		if op.Kind != item.KindTag && op.Kind != item.KindUntag {
			t.Errorf("RenameTag appended a %q op, want only %s/%s", op.Kind, item.KindTag, item.KindUntag)
		}
		if op.Item == "" {
			t.Errorf("RenameTag appended an op with no item: %+v", op)
		}
		var body struct{ Tags []string }
		if err := json.Unmarshal(op.Body, &body); err != nil {
			t.Errorf("op body %s: %v", op.Body, err)
		}
		for _, tg := range body.Tags {
			if !strings.HasPrefix(tg, "work") && !strings.HasPrefix(tg, "job") {
				t.Errorf("op on %s touches unrelated tag %q", op.Item, tg)
			}
		}
		touched[op.Item] = true
	}
	if !touched[a] || !touched[b] || touched[c] {
		t.Errorf("ops touched %v, want %s and %s only", touched, a, b)
	}

	// Replaying the log gives the renamed tags.
	m, err := item.Rebuild(ops)
	if err != nil {
		t.Fatal(err)
	}
	gotB, _ := m.Item(b)
	if got := sorted(gotB.Tags...); !slices.Equal(got, []string{"job", "job/clientA"}) {
		t.Errorf("replayed tags of b = %q, want [job job/clientA]", got)
	}
}

// Saved filters mentioning a renamed tag are rewritten to use the new tag
// (and reported), so they keep matching the same items.
func TestRenameTagRewritesSavedFilters(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	b := put(t, s, "b.txt", "b\n").ID
	mustTag(t, s, a, "work/clientA")
	mustTag(t, s, b, "work/clientA", "work/old")
	mustSave(t, s, "clientA", "tag:work/clientA -tag:work/old")
	mustSave(t, s, "workshop", "tag:workshop")
	mustSave(t, s, "home", "tag:home or tag:homework")
	before := findIDs(t, s, "@clientA")

	r, err := s.RenameTag("work", "job")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"clientA"}; !slices.Equal(r.Filters, want) {
		t.Errorf("RenameTag Filters = %q, want %q", r.Filters, want)
	}
	if got := findIDs(t, s, "@clientA"); !slices.Equal(got, before) || !slices.Equal(got, []string{a}) {
		t.Errorf("@clientA after rename = %q, want %q", got, before)
	}
	filters, err := s.Filters()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range filters {
		switch f.Name {
		case "clientA":
			if strings.Contains(f.Filter, "work") || !strings.Contains(f.Filter, "job/clientA") || !strings.Contains(f.Filter, "job/old") {
				t.Errorf("clientA filter = %q, want it rewritten to job/...", f.Filter)
			}
		case "workshop":
			if f.Filter != "tag:workshop" {
				t.Errorf("workshop filter = %q, want unchanged", f.Filter)
			}
		case "home":
			if f.Filter != "tag:home or tag:homework" {
				t.Errorf("home filter = %q, want unchanged", f.Filter)
			}
		}
	}
}

func TestRenameTagRewritesKeyValueTermsInSavedFilters(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.txt", "a\n").ID
	mustTag(t, s, a, "client:acme")
	mustSave(t, s, "acme", "client:acme or (tag:client:acme/old date:2026)")
	r, err := s.RenameTag("client:acme", "client:globex")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Filters, []string{"acme"}) {
		t.Errorf("Filters = %q, want [acme]", r.Filters)
	}
	fs, err := s.Filters()
	if err != nil {
		t.Fatal(err)
	}
	if want := "client:globex or (tag:client:globex/old date:2026)"; len(fs) != 1 || fs[0].Filter != want {
		t.Errorf("Filters = %+v, want acme = %q", fs, want)
	}
	if got := findIDs(t, s, "@acme"); !slices.Equal(got, []string{a}) {
		t.Errorf("@acme = %q, want [%s]", got, a)
	}
}
