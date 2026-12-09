package oplog_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/tanguy/mydata/backend/internal/oplog"
)

// clock returns a wall clock that yields the given instants in turn, then
// repeats the last one.
func clock(instants ...time.Time) func() time.Time {
	i := 0
	return func() time.Time {
		t := instants[i]
		if i < len(instants)-1 {
			i++
		}
		return t
	}
}

var t0 = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func op(kind, item string) oplog.Op {
	return oplog.Op{Kind: kind, Item: item, Body: json.RawMessage(`{"name":"x"}`)}
}

func appendAll(t *testing.T, l *oplog.Log, ops ...oplog.Op) []oplog.Op {
	t.Helper()
	var out []oplog.Op
	for _, o := range ops {
		got, err := l.Append(o)
		if err != nil {
			t.Fatalf("Append: %v", err)
		}
		out = append(out, got)
	}
	return out
}

func TestHLCOrdersByWallThenLogical(t *testing.T) {
	a := oplog.HLC{Wall: 10, Logical: 5}
	b := oplog.HLC{Wall: 11, Logical: 0}
	c := oplog.HLC{Wall: 11, Logical: 1}
	if !a.Less(b) || !b.Less(c) || !a.Less(c) {
		t.Error("want a < b < c")
	}
	if b.Less(a) || c.Less(b) || a.Less(a) {
		t.Error("Less is not a strict order")
	}
	if got := (oplog.HLC{Wall: t0.UnixNano()}).Time(); !got.Equal(t0) {
		t.Errorf("Time() = %v, want %v", got, t0)
	}
}

func TestAppendStampsTheWallClock(t *testing.T) {
	l, err := oplog.Open(t.TempDir(), clock(t0))
	if err != nil {
		t.Fatal(err)
	}
	got := appendAll(t, l, op("item.create", "A"))[0]
	if !got.HLC.Time().Equal(t0) {
		t.Errorf("HLC time = %v, want %v", got.HLC.Time(), t0)
	}
	if got.Kind != "item.create" || got.Item != "A" || string(got.Body) != `{"name":"x"}` {
		t.Errorf("Append changed the operation: %+v", got)
	}
}

func TestAppendIsStrictlyMonotonicEvenWhenTheClockStallsOrGoesBack(t *testing.T) {
	l, err := oplog.Open(t.TempDir(), clock(t0, t0, t0.Add(-time.Hour), t0.Add(time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	ops := appendAll(t, l, op("k", "A"), op("k", "B"), op("k", "C"), op("k", "D"))
	for i := 1; i < len(ops); i++ {
		if !ops[i-1].HLC.Less(ops[i].HLC) {
			t.Errorf("op %d HLC %+v is not after op %d HLC %+v", i, ops[i].HLC, i-1, ops[i-1].HLC)
		}
	}
	if !ops[3].HLC.Time().Equal(t0.Add(time.Second)) {
		t.Errorf("a clock ahead of the log is used as is: got %v", ops[3].HLC.Time())
	}
}

func TestOpsSurviveReopeningInHLCOrder(t *testing.T) {
	dir := t.TempDir()
	l, err := oplog.Open(dir, clock(t0, t0.Add(time.Minute)))
	if err != nil {
		t.Fatal(err)
	}
	written := appendAll(t, l, op("item.create", "A"), op("item.rename", "A"))

	l2, err := oplog.Open(dir, clock(t0)) // the clock is now behind the log
	if err != nil {
		t.Fatal(err)
	}
	got, err := l2.Ops()
	if err != nil {
		t.Fatalf("Ops: %v", err)
	}
	if !reflect.DeepEqual(got, written) {
		t.Fatalf("Ops after reopen = %+v, want %+v", got, written)
	}
	next := appendAll(t, l2, op("item.rename", "A"))[0]
	if !written[1].HLC.Less(next.HLC) {
		t.Errorf("append after reopen HLC %+v is not after the log's last %+v", next.HLC, written[1].HLC)
	}
	all, err := l2.Ops()
	if err != nil || len(all) != 3 || all[2].HLC != next.HLC {
		t.Errorf("Ops = %+v, %v; want the 3 ops in order", all, err)
	}
}

func TestEmptyLogHasNoOps(t *testing.T) {
	l, err := oplog.Open(t.TempDir(), clock(t0))
	if err != nil {
		t.Fatal(err)
	}
	ops, err := l.Ops()
	if err != nil || len(ops) != 0 {
		t.Fatalf("Ops = %v, %v; want none", ops, err)
	}
}

// A crash in the middle of an append leaves a final line without its
// newline: it was never acknowledged, so it is ignored and the next append
// replaces it.
func TestTornFinalLineIsIgnoredAndReplaced(t *testing.T) {
	dir := t.TempDir()
	l, err := oplog.Open(dir, clock(t0, t0.Add(time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	appendAll(t, l, op("item.create", "A"))
	f, err := os.OpenFile(filepath.Join(dir, "ops.jsonl"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"hlc":{"wall":1`); err != nil {
		t.Fatal(err)
	}
	f.Close()

	l, err = oplog.Open(dir, clock(t0.Add(time.Second)))
	if err != nil {
		t.Fatalf("Open with a torn final line: %v", err)
	}
	if ops, err := l.Ops(); err != nil || len(ops) != 1 {
		t.Fatalf("Ops = %d ops, %v; want 1 op", len(ops), err)
	}
	appendAll(t, l, op("item.rename", "A"))
	ops, err := l.Ops()
	if err != nil {
		t.Fatalf("Ops after append: %v", err)
	}
	if len(ops) != 2 || ops[1].Kind != "item.rename" {
		t.Fatalf("Ops = %+v, want create then rename", ops)
	}
}

func TestAppendAllStampsABatchInOrderAfterTheLog(t *testing.T) {
	dir := t.TempDir()
	l, err := oplog.Open(dir, clock(t0))
	if err != nil {
		t.Fatal(err)
	}
	first := appendAll(t, l, op("k", "a"))[0]
	batch, err := l.AppendAll([]oplog.Op{op("k", "b"), op("k", "c")})
	if err != nil {
		t.Fatal(err)
	}
	if len(batch) != 2 || !first.HLC.Less(batch[0].HLC) || !batch[0].HLC.Less(batch[1].HLC) {
		t.Fatalf("batch = %+v after %+v, want 2 ops stamped in order after it", batch, first.HLC)
	}
	l2, err := oplog.Open(dir, clock(t0))
	if err != nil {
		t.Fatal(err)
	}
	ops, err := l2.Ops()
	if err != nil {
		t.Fatal(err)
	}
	var items []string
	for _, o := range ops {
		items = append(items, o.Item)
	}
	if !reflect.DeepEqual(items, []string{"a", "b", "c"}) {
		t.Errorf("reopened ops = %q, want a b c", items)
	}
	if got, err := l.AppendAll(nil); err != nil || got != nil {
		t.Errorf("AppendAll(nil) = %v, %v; want nothing", got, err)
	}
}
