package item_test

import (
	"slices"
	"testing"

	"github.com/tanguy/mydata/backend/internal/item"
)

// sameTags compares tag lists, treating nil and empty alike.
func sameTags(got, want []string) bool {
	return len(got) == len(want) && (len(got) == 0 || slices.Equal(got, want))
}

func tags(t *testing.T, m *item.Model, id string) []string {
	t.Helper()
	it, ok := m.Item(id)
	if !ok {
		t.Fatalf("item %s not found", id)
	}
	return it.Tags
}

func TestCreateKeepsSystemTagsApartFromUserTags(t *testing.T) {
	c := report
	c.SystemTags = []string{"ext:md", "source:cli", "type:markdown"}
	m := rebuild(t, at(t, 0)(item.CreateOp("ID1", c)))
	it, _ := m.Item("ID1")
	if !sameTags(it.SystemTags, c.SystemTags) {
		t.Errorf("SystemTags = %q, want %q", it.SystemTags, c.SystemTags)
	}
	if len(it.Tags) != 0 {
		t.Errorf("Tags = %q, want none", it.Tags)
	}
}

func TestTagAddsSortedUserTagsAsASet(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.TagOp("ID1", []string{"work/clientA", "home"})),
		at(t, 2)(item.TagOp("ID1", []string{"client:acme", "home"})),
	)
	if got, want := tags(t, m, "ID1"), []string{"client:acme", "home", "work/clientA"}; !sameTags(got, want) {
		t.Errorf("Tags = %q, want %q", got, want)
	}
}

func TestUntagRemovesTagsAndALaterTagAddsThemBack(t *testing.T) {
	create := at(t, 0)(item.CreateOp("ID1", report))
	add := at(t, 1)(item.TagOp("ID1", []string{"work", "home"}))
	remove := at(t, 2)(item.UntagOp("ID1", []string{"work", "absent"}))
	if got, want := tags(t, rebuild(t, create, add, remove), "ID1"), []string{"home"}; !sameTags(got, want) {
		t.Errorf("after untag: Tags = %q, want %q", got, want)
	}
	again := at(t, 3)(item.TagOp("ID1", []string{"work"}))
	if got, want := tags(t, rebuild(t, create, add, remove, again), "ID1"), []string{"home", "work"}; !sameTags(got, want) {
		t.Errorf("after tag again: Tags = %q, want %q", got, want)
	}
}

func TestTagOpsApplyInHLCOrder(t *testing.T) {
	create := at(t, 0)(item.CreateOp("ID1", report))
	add := at(t, 1)(item.TagOp("ID1", []string{"work"}))
	remove := at(t, 2)(item.UntagOp("ID1", []string{"work"}))
	if got := tags(t, rebuild(t, remove, add, create), "ID1"); len(got) != 0 {
		t.Errorf("untag stamped after tag: Tags = %q, want none", got)
	}
	readd := at(t, 3)(item.TagOp("ID1", []string{"work"}))
	if got, want := tags(t, rebuild(t, readd, remove, create, add), "ID1"), []string{"work"}; !sameTags(got, want) {
		t.Errorf("tag stamped after untag: Tags = %q, want %q", got, want)
	}
}

func TestTagOfAnUnknownItemIsIgnored(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.TagOp("ghost", []string{"work"})),
		at(t, 2)(item.UntagOp("ghost", []string{"work"})),
	)
	if m.Len() != 1 {
		t.Errorf("Len = %d, want 1", m.Len())
	}
	if _, ok := m.Item("ghost"); ok {
		t.Error("a tag op created an item")
	}
}

func TestRenameKeepsTags(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.TagOp("ID1", []string{"work"})),
		at(t, 2)(item.RenameOp("ID1", "Quarterly")),
	)
	if got := tags(t, m, "ID1"); !sameTags(got, []string{"work"}) {
		t.Errorf("Tags = %q, want [work]", got)
	}
}

func TestItemReturnsACopyOfItsTags(t *testing.T) {
	c := report
	c.SystemTags = []string{"type:markdown"}
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", c)),
		at(t, 1)(item.TagOp("ID1", []string{"work"})),
	)
	it, _ := m.Item("ID1")
	if len(it.Tags) != 1 || len(it.SystemTags) != 1 {
		t.Fatalf("unexpected tags %q, system tags %q", it.Tags, it.SystemTags)
	}
	it.Tags[0] = "changed"
	it.SystemTags[0] = "changed"
	again, _ := m.Item("ID1")
	if again.Tags[0] != "work" || again.SystemTags[0] != "type:markdown" {
		t.Errorf("modifying a returned item changed the model: %+v", again)
	}
}

func TestItemsListsEveryItemByID(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("C", report)),
		at(t, 1)(item.CreateOp("A", report)),
		at(t, 2)(item.CreateOp("B", report)),
		at(t, 3)(item.TagOp("A", []string{"work"})),
	)
	items := m.Items()
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if !slices.Equal(ids, []string{"A", "B", "C"}) {
		t.Fatalf("Items IDs = %q, want [A B C]", ids)
	}
	if !sameTags(items[0].Tags, []string{"work"}) {
		t.Errorf("Items()[0].Tags = %q, want [work]", items[0].Tags)
	}
	if len(rebuild(t).Items()) != 0 {
		t.Error("an empty model has items")
	}
}
