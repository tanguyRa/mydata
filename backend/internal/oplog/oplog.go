// Package oplog is the operation log: an append-only log of metadata
// operations, each stamped with a hybrid logical clock (HLC), from which
// the item model is rebuilt (ADR-0004, PRD working assumption 3).
//
// On disk the log is one file, ops.jsonl: one JSON-encoded Op per line,
// appended in HLC order. Each append (one operation, or a batch with
// AppendAll) is a single write of newline-terminated lines, synced before
// it returns; a final line without its newline is a torn append that was
// never acknowledged, so readers ignore it and the next append cuts it
// off. The complete lines of a torn batch are kept: each line stands alone.
//
// M1-02 has one writer per log; exchanging operations with peers and
// merging come with replication (M3).
package oplog

import (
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
	ops, _, err := l.read()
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
	ops, err := l.AppendAll([]Op{op})
	if err != nil {
		return Op{}, err
	}
	return ops[0], nil
}

// AppendAll appends ops as Append does, in order, with one write and one
// sync for the whole batch (bulk writers such as import use it), and
// returns the stamped operations. A batch torn by a crash keeps its
// complete lines: each line is an operation of its own.
func (l *Log) AppendAll(ops []Op) ([]Op, error) {
	if len(ops) == 0 {
		return nil, nil
	}
	stamped := make([]Op, len(ops))
	last := l.last
	var buf bytes.Buffer
	for i, op := range ops {
		last = last.next(l.now())
		op.HLC = last
		line, err := json.Marshal(op)
		if err != nil {
			return nil, fmt.Errorf("oplog: encode: %w", err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
		stamped[i] = op
	}
	valid, err := l.validLen()
	if err != nil {
		return nil, err
	}
	_, statErr := os.Stat(l.path)
	created := os.IsNotExist(statErr)
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("oplog: %w", err)
	}
	// Cut off a torn final line, if any, so the new lines start clean.
	if err := f.Truncate(valid); err != nil {
		f.Close()
		return nil, fmt.Errorf("oplog: append: %w", err)
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return nil, fmt.Errorf("oplog: append: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return nil, fmt.Errorf("oplog: append: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("oplog: append: %w", err)
	}
	if created { // make the new file's directory entry durable too
		if err := syncDir(filepath.Dir(l.path)); err != nil {
			return nil, fmt.Errorf("oplog: append: %w", err)
		}
	}
	l.last = last
	return stamped, nil
}

// validLen is the length of the log file up to the end of its last
// complete (newline-terminated) line.
func (l *Log) validLen() (int64, error) {
	data, err := os.ReadFile(l.path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("oplog: %w", err)
	}
	return int64(bytes.LastIndexByte(data, '\n') + 1), nil
}

// Ops returns every operation in the log, in HLC order.
func (l *Log) Ops() ([]Op, error) {
	ops, _, err := l.read()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].HLC.Less(ops[j].HLC) })
	return ops, nil
}

// read returns the operations in file order and the length of the file up
// to the end of its last complete (newline-terminated) line.
func (l *Log) read() ([]Op, int64, error) {
	data, err := os.ReadFile(l.path)
	if os.IsNotExist(err) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("oplog: %w", err)
	}
	data = data[:bytes.LastIndexByte(data, '\n')+1] // drop a torn final line
	var ops []Op
	for n, line := range bytes.SplitAfter(data, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var op Op
		if err := json.Unmarshal(line, &op); err != nil {
			return nil, 0, fmt.Errorf("oplog: %s line %d: %w", l.path, n+1, err)
		}
		ops = append(ops, op)
	}
	return ops, int64(len(data)), nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
