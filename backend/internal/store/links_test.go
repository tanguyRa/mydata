package store_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/store"
)

func link(t *testing.T, s *store.Store, from, to, typ string) item.Link {
	t.Helper()
	l, err := s.Link(from, to, typ)
	if err != nil {
		t.Fatalf("Link(%s, %s, %q): %v", from, to, typ, err)
	}
	return l
}

func TestLinkShowsOnBothItemsAndPersists(t *testing.T) {
	dir, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	b := put(t, s, "b.md", "# B\n")
	ab := item.Link{From: a.ID, To: b.ID, Type: item.LinkReferences}
	if got := link(t, s, a.ID, b.ID, item.LinkReferences); got != ab {
		t.Errorf("Link = %v, want %v", got, ab)
	}
	s, err := store.Open(dir, store.WithClock(fixedClock))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Item(a.ID); !slices.Equal(got.LinksOut, []item.Link{ab}) || len(got.LinksIn) != 0 {
		t.Errorf("A after reopen: LinksOut = %v, LinksIn = %v; want out [%v]", got.LinksOut, got.LinksIn, ab)
	}
	if got, _ := s.Item(b.ID); len(got.LinksOut) != 0 || !slices.Equal(got.LinksIn, []item.Link{ab}) {
		t.Errorf("B after reopen: LinksOut = %v, LinksIn = %v; want in [%v]", got.LinksOut, got.LinksIn, ab)
	}
}

func TestLinkTrimsTheTypeAndAcceptsFreeFormTypes(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	b := put(t, s, "b.md", "# B\n")
	if got := link(t, s, a.ID, b.ID, "  cites "); got.Type != "cites" {
		t.Errorf("Link type = %q, want %q", got.Type, "cites")
	}
	if got, _ := s.Item(a.ID); len(got.LinksOut) != 1 || got.LinksOut[0].Type != "cites" {
		t.Errorf("LinksOut = %v, want one cites link", got.LinksOut)
	}
}

func TestLinkRejectsInvalidTypes(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	b := put(t, s, "b.md", "# B\n")
	for _, typ := range []string{"", "  ", "two words", "a\tb"} {
		if _, err := s.Link(a.ID, b.ID, typ); !errors.Is(err, item.ErrInvalidLinkType) {
			t.Errorf("Link type %q: err = %v, want ErrInvalidLinkType", typ, err)
		}
	}
	if got, _ := s.Item(a.ID); len(got.LinksOut) != 0 {
		t.Errorf("LinksOut = %v, want none", got.LinksOut)
	}
}

func TestLinkAndUnlinkUnknownItemsAreNotFound(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	const missing = "does-not-exist"
	if _, err := s.Link(a.ID, missing, item.LinkReferences); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Link to unknown: err = %v, want ErrNotFound", err)
	}
	if _, err := s.Link(missing, a.ID, item.LinkReferences); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Link from unknown: err = %v, want ErrNotFound", err)
	}
	if err := s.Unlink(a.ID, missing, item.LinkReferences); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Unlink to unknown: err = %v, want ErrNotFound", err)
	}
	if got, _ := s.Item(a.ID); len(got.LinksOut)+len(got.LinksIn) != 0 {
		t.Errorf("A links = %v / %v, want none", got.LinksOut, got.LinksIn)
	}
}

func TestUnlinkRemovesOneTypedLink(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	b := put(t, s, "b.md", "# B\n")
	link(t, s, a.ID, b.ID, item.LinkReferences)
	link(t, s, a.ID, b.ID, item.LinkAttachmentOf)
	if err := s.Unlink(a.ID, b.ID, item.LinkReferences); err != nil {
		t.Fatal(err)
	}
	if err := s.Unlink(a.ID, b.ID, "never-linked"); err != nil {
		t.Errorf("Unlink of a missing link: %v, want a no-op", err)
	}
	want := []item.Link{{From: a.ID, To: b.ID, Type: item.LinkAttachmentOf}}
	if got, _ := s.Item(a.ID); !slices.Equal(got.LinksOut, want) {
		t.Errorf("LinksOut = %v, want %v", got.LinksOut, want)
	}
}

func TestFindFollowsLinksAsTheyChange(t *testing.T) {
	_, s := newStore(t)
	a := put(t, s, "a.md", "# A\n")
	b := put(t, s, "b.md", "# B\n")
	put(t, s, "c.md", "# C\n")
	if got := findIDs(t, s, "linked:"+b.ID); len(got) != 0 {
		t.Fatalf("Find(linked:B) before linking = %q, want nothing", got)
	}
	link(t, s, a.ID, b.ID, item.LinkReferences)
	if got := findIDs(t, s, "linked:"+b.ID); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("Find(linked:B) = %q, want [A]", got)
	}
	if got := findIDs(t, s, "links-to:"+b.ID); !slices.Equal(got, []string{a.ID}) {
		t.Errorf("Find(links-to:B) = %q, want [A]", got)
	}
	if got := findIDs(t, s, "linked-from:"+a.ID); !slices.Equal(got, []string{b.ID}) {
		t.Errorf("Find(linked-from:A) = %q, want [B]", got)
	}
	if got := findIDs(t, s, "linked:"+b.ID+"/attachment-of"); len(got) != 0 {
		t.Errorf("Find(linked:B/attachment-of) = %q, want nothing", got)
	}
	if err := s.Unlink(a.ID, b.ID, item.LinkReferences); err != nil {
		t.Fatal(err)
	}
	if got := findIDs(t, s, "linked:"+b.ID); len(got) != 0 {
		t.Errorf("Find(linked:B) after unlink = %q, want nothing", got)
	}
}
