// Package oplog is the operation log: an append-only log of metadata
// operations, each stamped with a hybrid logical clock (HLC), from which
// the item model is rebuilt (ADR-0004, PRD working assumption 3).
//
// M1-02 has one writer per log; exchanging operations with peers and
// merging come with replication (M3).
package oplog

import (
	"encoding/json"
	"errors"
	"time"
)

var errNotImplemented = errors.New("oplog: not implemented")

// HLC is a hybrid logical clock timestamp: wall-clock nanoseconds since the
// Unix epoch, and a logical counter that orders operations stamped within
// the same nanosecond or while the wall clock goes backwards.
type HLC struct {
	Wall    int64  `json:"wall"`
	Logical uint32 `json:"logical"`
}

// Less reports whether h orders before o.
func (h HLC) Less(o HLC) bool { return false }

// Time is the wall-clock part of h.
func (h HLC) Time() time.Time { return time.Time{} }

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
	dir string
	now func() time.Time
}

// Open opens (creating it if needed) the log in dir. now is the wall clock
// used to stamp appended operations.
func Open(dir string, now func() time.Time) (*Log, error) {
	return &Log{dir: dir, now: now}, nil
}

// Append stamps op with an HLC later than every operation already in the
// log, even if the wall clock went backwards, stores it durably and returns
// the stamped operation. Any HLC already set on op is replaced.
func (l *Log) Append(op Op) (Op, error) { return Op{}, errNotImplemented }

// Ops returns every operation in the log, in HLC order.
func (l *Log) Ops() ([]Op, error) { return nil, errNotImplemented }
