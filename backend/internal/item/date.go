package item

import (
	"time"

	"github.com/tanguy/mydata/backend/internal/oplog"
)

// Event date sources (Item.EventDateSource), by precedence (PRD): a user
// override, then the date the content declares (other source-specific
// dates: later tickets), then the import mtime, then the ingestion time.
const (
	DateSourceOverride = "override"
	// DateSourceContent: the date the content declares (Markdown front
	// matter `date:`, package extract); it follows the current version.
	DateSourceContent  = "content"
	DateSourceMtime    = "mtime"
	DateSourceIngested = "ingested"
)

// KindSetDate sets or clears the user's event date override (last writer,
// by HLC, wins).
const KindSetDate = "item.set_date"

// setDateBody is the body of item.set_date; a nil Date clears the
// override.
type setDateBody struct {
	Date *time.Time `json:"date"`
}

// SetDateOp returns the operation overriding item id's event date with d
// (kept in UTC).
func SetDateOp(id string, d time.Time) (oplog.Op, error) {
	u := d.UTC()
	return newOp(KindSetDate, id, setDateBody{Date: &u})
}

// ClearDateOp returns the operation dropping item id's event date
// override, so its event date is the one it would have without one.
func ClearDateOp(id string) (oplog.Op, error) {
	return newOp(KindSetDate, id, setDateBody{})
}

// applySetDate applies an item.set_date body to e.
func (e *entry) applySetDate(b setDateBody) {
	e.override = nil
	if b.Date != nil {
		u := b.Date.UTC()
		e.override = &u
	}
	e.resolveDate()
}

// resolveDate sets e's event date by precedence: the user's override, the
// date the current version's content declares, then the date it was
// created with (mtime or ingestion time).
func (e *entry) resolveDate() {
	switch {
	case e.override != nil:
		e.EventDate, e.EventDateSource = *e.override, DateSourceOverride
	case e.Current().ContentDate != nil:
		e.EventDate, e.EventDateSource = e.Current().ContentDate.UTC(), DateSourceContent
	default:
		e.EventDate, e.EventDateSource = e.baseDate, e.baseSource
	}
}
