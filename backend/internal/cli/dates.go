package cli

import (
	"time"

	"github.com/tanguy/mydata/backend/internal/item"
)

// set-date

// runSetDate overrides an item's event date with a day (YYYY-MM-DD,
// midnight UTC) or an RFC 3339 time (kept to the second, in UTC), or drops
// the override with --clear. It prints the item, like show.
func runSetDate(e *env, args []string) (result, error) {
	fs := flags("set-date")
	clear := fs.Bool("clear", false, "drop the override")
	pos, err := parseFlags(fs, args, 1, 2)
	if err != nil {
		return nil, err
	}
	if *clear == (len(pos) == 2) {
		return nil, usageError("set-date: give either a date or --clear")
	}
	id := pos[0]
	var d time.Time
	if !*clear {
		if d, err = parseEventDate(pos[1]); err != nil {
			return nil, err
		}
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	var it item.Item
	if *clear {
		it, err = s.ClearDate(id)
	} else {
		it, err = s.SetDate(id, d)
	}
	if err != nil {
		return nil, itemError(err, id)
	}
	return newItemResult(it), nil
}

// parseEventDate parses a set-date date: YYYY-MM-DD or RFC 3339.
func parseEventDate(v string) (time.Time, error) {
	if d, err := time.Parse(time.DateOnly, v); err == nil {
		return d, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC().Truncate(time.Second), nil
	}
	return time.Time{}, newError(codeInvalidDate, "invalid date %q (want YYYY-MM-DD or an RFC 3339 time)", v)
}
