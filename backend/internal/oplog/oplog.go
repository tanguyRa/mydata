// Package oplog is the operation log: an append-only log of metadata
// operations, each stamped with a hybrid logical clock (HLC), from which
// the item model is rebuilt (ADR-0004, PRD working assumption 3).
//
// On disk the log is one file, ops.jsonl: one JSON-encoded Op per line,
// appended in HLC order.
//
// M1-02 has one writer per log; exchanging operations with peers and
// merging come with replication (M3).
package oplog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const fileName = "ops.jsonl"

// HLC is a hybrid logical clock timestamp: wall-clock nanoseconds since the
// Unix epoch, and a logical counter that orders operations stamped within
// the same nanosecond or while the wall clock goes backwards.
type HLC struct {
	Wall    int64  `json:"wall"`
	Logical uint32 `json:"logical"`
}

// Less reports whether h orders before o.
func (h HLC) Less(o HLC) bool {
	if h.Wall != o.Wall {
		return h.Wall < o.Wall
	}
	return h.Logical < o.Logical
}

// Time is the wall-clock part of h.
func (h HLC) Time() time.Time { return time.Unix(0, h.Wall).UTC() }

// next returns the HLC to stamp a local event with, given the latest HLC
// seen and the wall clock.
func (h HLC) next(now time.Time) HLC {
	if wall := now.UnixNano(); wall > h.Wall {
		return HLC{Wall: wall}
	}
	return HLC{Wall: h.Wall, Logical: h.Logical + 1}
}

// Op is one operation. Kind and Body belong to the layer that defines the
// operation (the item model); the log only stamps, stores and orders them.
type Op struct {
	HLC  HLC             `json:"hlc"`
	Kind string          `json:"kind"`
	Item string          `json:"item"`
	Body json.RawMessage `json:"body,omitempty"`
}

// Log is an operation log stored in a directory.
type Log struct {
	path string
	now  func() time.Time
	last HLC // latest HLC in the log
}

// Open opens (creating it if needed) the log in dir. now is the wall clock
// used to stamp appended operations.
func Open(dir string, now func() time.Time) (*Log, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("oplog: create log: %w", err)
	}
	l := &Log{path: filepath.Join(dir, fileName), now: now}
	ops, err := l.read()
	if err != nil {
		return nil, err
	}
	for _, op := range ops {
		if l.last.Less(op.HLC) {
			l.last = op.HLC
		}
	}
	return l, nil
}

// Append stamps op with an HLC later than every operation already in the
// log, even if the wall clock went backwards, stores it durably and returns
// the stamped operation. Any HLC already set on op is replaced.
func (l *Log) Append(op Op) (Op, error) {
	op.HLC = l.last.next(l.now())
	line, err := json.Marshal(op)
	if err != nil {
		return Op{}, fmt.Errorf("oplog: encode: %w", err)
	}
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return Op{}, fmt.Errorf("oplog: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return Op{}, fmt.Errorf("oplog: append: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return Op{}, fmt.Errorf("oplog: append: %w", err)
	}
	if err := f.Close(); err != nil {
		return Op{}, fmt.Errorf("oplog: append: %w", err)
	}
	l.last = op.HLC
	return op, nil
}

// Ops returns every operation in the log, in HLC order.
func (l *Log) Ops() ([]Op, error) {
	ops, err := l.read()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].HLC.Less(ops[j].HLC) })
	return ops, nil
}

func (l *Log) read() ([]Op, error) {
	data, err := os.ReadFile(l.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("oplog: %w", err)
	}
	var ops []Op
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, len(data)+1)
	for n := 1; sc.Scan(); n++ {
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var op Op
		if err := json.Unmarshal(sc.Bytes(), &op); err != nil {
			return nil, fmt.Errorf("oplog: %s line %d: %w", l.path, n, err)
		}
		ops = append(ops, op)
	}
	return ops, sc.Err()
}
