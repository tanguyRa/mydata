package item

import (
	"errors"
	"time"

	"github.com/tanguy/mydata/backend/internal/oplog"
)

// Event date sources (Item.EventDateSource), by precedence (PRD): a user
// override, then source-specific dates (later tickets), then the import
// mtime, then the ingestion time.
const (
	DateSourceOverride = "override"
	DateSourceMtime    = "mtime"
	DateSourceIngested = "ingested"
)

// KindSetDate sets or clears the user's event date override (last writer,
// by HLC, wins).
const KindSetDate = "item.set_date"

// SetDateOp returns the operation overriding item id's event date with d.
func SetDateOp(id string, d time.Time) (oplog.Op, error) {
	return oplog.Op{}, errors.New("item: SetDateOp not implemented") // TODO(M1-05)
}

// ClearDateOp returns the operation dropping item id's event date
// override, so its event date is the one it had before any override.
func ClearDateOp(id string) (oplog.Op, error) {
	return oplog.Op{}, errors.New("item: ClearDateOp not implemented") // TODO(M1-05)
}
