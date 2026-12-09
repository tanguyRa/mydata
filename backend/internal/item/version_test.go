package item_test

import (
	"testing"

	"github.com/tanguy/mydata/backend/internal/chunk"
	"github.com/tanguy/mydata/backend/internal/item"
)

var v2 = item.Version{Chunks: []chunk.ID{chunk.Sum([]byte("# Report v2"))}, Size: 11}

func TestVersionOpAddsTheNewCurrentVersion(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 5)(item.VersionOp("ID1", v2)),
	)
	it, ok := m.Item("ID1")
	if !ok {
		t.Fatal("item ID1 not found")
	}
	if len(it.Versions) != 2 {
		t.Fatalf("got %d versions, want 2", len(it.Versions))
	}
	if cur := it.Current(); cur.Size != 11 || len(cur.Chunks) != 1 || cur.Chunks[0] != v2.Chunks[0] {
		t.Errorf("Current = %+v, want v2", cur)
	}
	if first := it.Versions[0]; first.Size != 8 || first.Chunks[0] != report.Version.Chunks[0] {
		t.Errorf("Versions[0] = %+v, want the created version", first)
	}
	if !it.Versions[0].Created.Equal(t0) {
		t.Errorf("Versions[0].Created = %v, want %v", it.Versions[0].Created, t0)
	}
	if want := t0.Add(5e9); !it.Versions[1].Created.Equal(want) {
		t.Errorf("Versions[1].Created = %v, want %v", it.Versions[1].Created, want)
	}
	if it.ID != "ID1" || it.Name != "report.md" || !it.Created.Equal(t0) {
		t.Errorf("a version changed the item's identity: %+v", it)
	}
	if m.LogicalBytes() != 11 {
		t.Errorf("LogicalBytes = %d, want the current version's 11", m.LogicalBytes())
	}
}

func TestVersionsAreOrderedByHLC(t *testing.T) {
	v3 := item.Version{Chunks: []chunk.ID{chunk.Sum([]byte("v3"))}, Size: 2}
	m := rebuild(t,
		at(t, 2)(item.VersionOp("ID1", v3)),
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.VersionOp("ID1", v2)),
	)
	it, _ := m.Item("ID1")
	if len(it.Versions) != 3 {
		t.Fatalf("got %d versions, want 3", len(it.Versions))
	}
	if it.Versions[1].Size != 11 || it.Current().Size != 2 {
		t.Errorf("versions out of HLC order: %+v", it.Versions)
	}
}

func TestVersionOfAnUnknownItemIsIgnored(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.VersionOp("ghost", v2)),
	)
	if m.Len() != 1 {
		t.Errorf("Len = %d, want 1", m.Len())
	}
	if _, ok := m.Item("ghost"); ok {
		t.Error("a version op created an item")
	}
	if it, _ := m.Item("ID1"); len(it.Versions) != 1 {
		t.Errorf("ID1 has %d versions, want 1", len(it.Versions))
	}
}

func TestItemReturnsACopyOfTheVersions(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.VersionOp("ID1", v2)),
	)
	it, _ := m.Item("ID1")
	if len(it.Versions) != 2 {
		t.Fatalf("got %d versions, want 2", len(it.Versions))
	}
	it.Versions[0].Size = 999
	if again, _ := m.Item("ID1"); again.Versions[0].Size != 8 {
		t.Error("mutating a returned item changed the model")
	}
}
