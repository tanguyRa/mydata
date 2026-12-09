package item_test

import (
	"slices"
	"testing"

	"github.com/tanguy/mydata/backend/internal/item"
)

func links(t *testing.T, m *item.Model, id string) (out, in []item.Link) {
	t.Helper()
	it, ok := m.Item(id)
	if !ok {
		t.Fatalf("item %s not found", id)
	}
	return it.LinksOut, it.LinksIn
}

func sameLinks(got, want []item.Link) bool {
	return len(got) == len(want) && (len(got) == 0 || slices.Equal(got, want))
}

func TestLinkIsOutgoingOnTheSourceAndIncomingOnTheTarget(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.CreateOp("B", report)),
		at(t, 2)(item.LinkOp("A", "B", item.LinkReferences)),
	)
	ab := item.Link{From: "A", To: "B", Type: item.LinkReferences}
	out, in := links(t, m, "A")
	if !sameLinks(out, []item.Link{ab}) || len(in) != 0 {
		t.Errorf("A: LinksOut = %v, LinksIn = %v; want out [%v], no in", out, in, ab)
	}
	out, in = links(t, m, "B")
	if len(out) != 0 || !sameLinks(in, []item.Link{ab}) {
		t.Errorf("B: LinksOut = %v, LinksIn = %v; want no out, in [%v]", out, in, ab)
	}
}

func TestLinksAreAnAddRemoveSetKeyedByTargetAndType(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.CreateOp("B", report)),
		at(t, 2)(item.CreateOp("C", report)),
		at(t, 3)(item.LinkOp("A", "C", item.LinkReferences)),
		at(t, 4)(item.LinkOp("A", "B", item.LinkReferences)),
		at(t, 5)(item.LinkOp("A", "B", item.LinkReferences)), // twice: one link
		at(t, 6)(item.LinkOp("A", "B", item.LinkAttachmentOf)),
		at(t, 7)(item.LinkOp("A", "B", "cites")),
	)
	want := []item.Link{
		{From: "A", To: "B", Type: item.LinkAttachmentOf},
		{From: "A", To: "B", Type: "cites"},
		{From: "A", To: "B", Type: item.LinkReferences},
		{From: "A", To: "C", Type: item.LinkReferences},
	}
	if out, _ := links(t, m, "A"); !sameLinks(out, want) {
		t.Errorf("A LinksOut =\n%v\nwant (sorted by type, then target)\n%v", out, want)
	}
}

func TestUnlinkRemovesOnlyThatTypeAndALaterLinkAddsItBack(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.CreateOp("B", report)),
		at(t, 2)(item.LinkOp("A", "B", item.LinkReferences)),
		at(t, 3)(item.LinkOp("A", "B", item.LinkAttachmentOf)),
		at(t, 4)(item.UnlinkOp("A", "B", item.LinkReferences)),
		at(t, 5)(item.UnlinkOp("A", "B", "never-linked")),
	)
	left := []item.Link{{From: "A", To: "B", Type: item.LinkAttachmentOf}}
	if out, _ := links(t, m, "A"); !sameLinks(out, left) {
		t.Errorf("after unlink A LinksOut = %v, want %v", out, left)
	}
	if _, in := links(t, m, "B"); !sameLinks(in, left) {
		t.Errorf("after unlink B LinksIn = %v, want %v", in, left)
	}

	m = rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.CreateOp("B", report)),
		at(t, 2)(item.LinkOp("A", "B", item.LinkReferences)),
		at(t, 3)(item.UnlinkOp("A", "B", item.LinkReferences)),
		at(t, 4)(item.LinkOp("A", "B", item.LinkReferences)),
	)
	back := []item.Link{{From: "A", To: "B", Type: item.LinkReferences}}
	if out, _ := links(t, m, "A"); !sameLinks(out, back) {
		t.Errorf("after link, unlink, link: A LinksOut = %v, want %v", out, back)
	}
}

func TestLinkOpsReplayInHLCOrderWhateverTheirOrderInTheLog(t *testing.T) {
	m := rebuild(t,
		at(t, 3)(item.LinkOp("A", "B", item.LinkReferences)),
		at(t, 2)(item.UnlinkOp("A", "B", item.LinkReferences)),
		at(t, 1)(item.CreateOp("B", report)),
		at(t, 0)(item.CreateOp("A", report)),
	)
	want := []item.Link{{From: "A", To: "B", Type: item.LinkReferences}}
	if out, _ := links(t, m, "A"); !sameLinks(out, want) {
		t.Errorf("A LinksOut = %v, want %v (the link is later than the unlink)", out, want)
	}
}

func TestSnapshotsDoNotShareLinks(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.CreateOp("B", report)),
		at(t, 2)(item.LinkOp("A", "B", item.LinkReferences)),
	)
	a, _ := m.Item("A")
	if len(a.LinksOut) != 1 {
		t.Fatalf("A LinksOut = %v, want one link", a.LinksOut)
	}
	a.LinksOut[0].Type = "changed"
	if out, _ := links(t, m, "A"); out[0].Type != item.LinkReferences {
		t.Errorf("changing a snapshot changed the model: %v", out)
	}
}

func TestLinkToAnItemCreatedLaterByHLCIsKept(t *testing.T) {
	// With replication, a link can sort before the create of its target
	// (or source): whether its ends exist is judged after the whole log.
	m := rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.LinkOp("A", "B", item.LinkReferences)),
		at(t, 2)(item.CreateOp("B", report)),
	)
	want := []item.Link{{From: "A", To: "B", Type: item.LinkReferences}}
	if out, _ := links(t, m, "A"); !sameLinks(out, want) {
		t.Errorf("A LinksOut = %v, want %v", out, want)
	}
	if _, in := links(t, m, "B"); !sameLinks(in, want) {
		t.Errorf("B LinksIn = %v, want %v", in, want)
	}
}

func TestLinksWithAMissingEndAreIgnored(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.LinkOp("A", "GHOST", item.LinkReferences)),
		at(t, 2)(item.LinkOp("GHOST", "A", item.LinkReferences)),
	)
	if out, in := links(t, m, "A"); len(out) != 0 || len(in) != 0 {
		t.Errorf("A LinksOut = %v, LinksIn = %v; want none (GHOST was never created)", out, in)
	}
}
