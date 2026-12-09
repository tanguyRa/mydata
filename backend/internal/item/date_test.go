package item_test

import (
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
)

func eventDate(t *testing.T, m *item.Model, id string) (time.Time, string) {
	t.Helper()
	it, ok := m.Item(id)
	if !ok {
		t.Fatalf("item %s not found", id)
	}
	return it.EventDate, it.EventDateSource
}

func checkDate(t *testing.T, m *item.Model, id string, want time.Time, source string) {
	t.Helper()
	got, src := eventDate(t, m, id)
	if !got.Equal(want) || src != source {
		t.Errorf("event date = %v (%s), want %v (%s)", got, src, want, source)
	}
}

var (
	mtime    = time.Date(2019, 5, 1, 12, 0, 0, 0, time.UTC)
	override = time.Date(2021, 2, 3, 0, 0, 0, 0, time.UTC)
	later    = time.Date(2022, 7, 8, 0, 0, 0, 0, time.UTC)
)

func fromMtime() item.Create {
	c := report
	c.EventDate = mtime
	c.EventDateSource = item.DateSourceMtime
	return c
}

func TestCreateKeepsTheEventDateSource(t *testing.T) {
	m := rebuild(t, at(t, 0)(item.CreateOp("ID1", fromMtime())))
	checkDate(t, m, "ID1", mtime, item.DateSourceMtime)

	c := report
	c.EventDateSource = item.DateSourceIngested
	m = rebuild(t, at(t, 0)(item.CreateOp("ID2", c)))
	checkDate(t, m, "ID2", report.EventDate, item.DateSourceIngested)
}

func TestSetDateOverridesAndClearRestores(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", fromMtime())),
		at(t, 1)(item.SetDateOp("ID1", override)),
	)
	checkDate(t, m, "ID1", override, item.DateSourceOverride)

	m = rebuild(t,
		at(t, 0)(item.CreateOp("ID1", fromMtime())),
		at(t, 1)(item.SetDateOp("ID1", override)),
		at(t, 2)(item.ClearDateOp("ID1")),
	)
	checkDate(t, m, "ID1", mtime, item.DateSourceMtime)
}

func TestTheLatestDateOpWinsByHLC(t *testing.T) {
	// Ops out of slice order: what counts is the latest by HLC.
	m := rebuild(t,
		at(t, 2)(item.SetDateOp("ID1", later)),
		at(t, 0)(item.CreateOp("ID1", fromMtime())),
		at(t, 1)(item.SetDateOp("ID1", override)),
	)
	checkDate(t, m, "ID1", later, item.DateSourceOverride)

	m = rebuild(t,
		at(t, 3)(item.ClearDateOp("ID1")),
		at(t, 0)(item.CreateOp("ID1", fromMtime())),
		at(t, 4)(item.SetDateOp("ID1", override)),
		at(t, 2)(item.SetDateOp("ID1", later)),
	)
	checkDate(t, m, "ID1", override, item.DateSourceOverride)
}

func TestClearWithoutAnOverrideIsANoOp(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", fromMtime())),
		at(t, 1)(item.ClearDateOp("ID1")),
	)
	checkDate(t, m, "ID1", mtime, item.DateSourceMtime)
}

func TestSetDateOfAnUnknownItemIsIgnored(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.SetDateOp("nope", override)),
		at(t, 1)(item.CreateOp("ID1", fromMtime())),
	)
	if m.Len() != 1 {
		t.Fatalf("Len = %d, want 1", m.Len())
	}
	checkDate(t, m, "ID1", mtime, item.DateSourceMtime)
}

func TestOverrideIsKeptInUTC(t *testing.T) {
	paris := time.FixedZone("CEST", 2*3600)
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", fromMtime())),
		at(t, 1)(item.SetDateOp("ID1", time.Date(2021, 2, 3, 10, 20, 30, 0, paris))),
	)
	got, _ := eventDate(t, m, "ID1")
	if want := time.Date(2021, 2, 3, 8, 20, 30, 0, time.UTC); !got.Equal(want) || got.Location() != time.UTC {
		t.Errorf("event date = %v, want %v in UTC", got, want)
	}
}

func TestTagsAndRenameKeepTheOverride(t *testing.T) {
	m := rebuild(t,
		at(t, 0)(item.CreateOp("ID1", fromMtime())),
		at(t, 1)(item.SetDateOp("ID1", override)),
		at(t, 2)(item.TagOp("ID1", []string{"work"})),
		at(t, 3)(item.RenameOp("ID1", "renamed")),
	)
	checkDate(t, m, "ID1", override, item.DateSourceOverride)
}
