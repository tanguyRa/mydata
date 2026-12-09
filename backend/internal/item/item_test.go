package item_test

import (
	"regexp"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/chunk"
	"github.com/tanguy/mydata/backend/internal/item"
	"github.com/tanguy/mydata/backend/internal/oplog"
)

var t0 = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

// at returns a function stamping an operation as the log would, at t0 + n
// seconds: at(t, 1)(item.RenameOp(id, name)).
func at(t *testing.T, n int) func(oplog.Op, error) oplog.Op {
	return func(op oplog.Op, err error) oplog.Op {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		op.HLC = oplog.HLC{Wall: t0.Add(time.Duration(n) * time.Second).UnixNano()}
		return op
	}
}

func rebuild(t *testing.T, ops ...oplog.Op) *item.Model {
	t.Helper()
	m, err := item.Rebuild(ops)
	if err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	return m
}

var report = item.Create{
	Name:        "report.md",
	ContentType: "text/markdown",
	EventDate:   time.Date(2025, 12, 31, 8, 0, 0, 0, time.UTC),
	Version:     item.Version{Chunks: []chunk.ID{chunk.Sum([]byte("# Report"))}, Size: 8},
}

func TestNewIDIsAULIDOrderedByTime(t *testing.T) {
	ulid := regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)
	a, b := item.NewID(t0), item.NewID(t0)
	later := item.NewID(t0.Add(time.Millisecond))
	for _, id := range []string{a, b, later} {
		if !ulid.MatchString(id) {
			t.Fatalf("NewID = %q, want a ULID", id)
		}
	}
	if a == b {
		t.Errorf("two IDs at the same instant are equal: %s", a)
	}
	if !(a < later && b < later) {
		t.Errorf("IDs do not sort by time: %s, %s, then %s", a, b, later)
	}
	if a[:10] != b[:10] {
		t.Errorf("IDs at the same instant have different time parts: %s, %s", a, b)
	}
}

func TestCreateThenRebuild(t *testing.T) {
	m := rebuild(t, at(t, 0)(item.CreateOp("ID1", report)))
	if m.Len() != 1 {
		t.Fatalf("Len = %d, want 1", m.Len())
	}
	it, ok := m.Item("ID1")
	if !ok {
		t.Fatal("item ID1 not found")
	}
	if it.ID != "ID1" || it.Name != "report.md" || it.ContentType != "text/markdown" ||
		!it.EventDate.Equal(report.EventDate) || !it.Created.Equal(t0) {
		t.Errorf("unexpected item %+v", it)
	}
	if len(it.Versions) != 1 || it.Current().Size != 8 || len(it.Current().Chunks) != 1 ||
		it.Current().Chunks[0] != report.Version.Chunks[0] {
		t.Errorf("unexpected versions %+v", it.Versions)
	}
	if _, ok := m.Item("nope"); ok {
		t.Error("unknown item found")
	}
}

func TestRenameKeepsTheIDAndAddsNoVersion(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.RenameOp("ID1", "Quarterly report")),
	)
	it, _ := m.Item("ID1")
	if it.ID != "ID1" || it.Name != "Quarterly report" || len(it.Versions) != 1 || !it.Created.Equal(t0) {
		t.Errorf("unexpected item after rename %+v", it)
	}
}

func TestRebuildAppliesOpsInHLCOrderAndTheLatestRenameWins(t *testing.T) {
	create := at(t, 0)(item.CreateOp("ID1", report))
	first := at(t, 1)(item.RenameOp("ID1", "first"))
	second := at(t, 2)(item.RenameOp("ID1", "second"))
	m := rebuild(t, second, create, first)
	if it, _ := m.Item("ID1"); it.Name != "second" {
		t.Errorf("name = %q, want %q", it.Name, "second")
	}
}

func TestRenameOfAnUnknownItemIsIgnored(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", report)),
		at(t, 1)(item.RenameOp("ghost", "boo")),
	)
	if m.Len() != 1 {
		t.Errorf("Len = %d, want 1", m.Len())
	}
	if _, ok := m.Item("ghost"); ok {
		t.Error("a rename created an item")
	}
}

func TestSeveralItems(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("A", report)),
		at(t, 1)(item.CreateOp("B", item.Create{Name: "empty.txt", Version: item.Version{}})),
		at(t, 2)(item.CreateOp("C", report)),
	)
	if m.Len() != 3 {
		t.Fatalf("Len = %d, want 3", m.Len())
	}
	b, ok := m.Item("B")
	if !ok || b.Name != "empty.txt" || b.Current().Size != 0 || len(b.Versions) != 1 {
		t.Errorf("unexpected empty item %+v", b)
	}
}

func TestEmptyLogHasNoItems(t *testing.T) {
	if m := rebuild(t); m.Len() != 0 {
		t.Errorf("Len = %d, want 0", m.Len())
	}
}
