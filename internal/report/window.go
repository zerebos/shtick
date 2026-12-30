package report

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Window includes both endpoints at the same second resolution as the log.
// A nil window means all time, including entries without timestamps.
type Window struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Label string `json:"-"`
}

// Since accepts a rolling interval or the beginning of a local calendar day.
func Since(value string, now time.Time) (*Window, error) {
	if date, err := time.ParseInLocation(time.DateOnly, value, now.Location()); err == nil {
		if date.After(now) {
			return nil, fmt.Errorf("date %s is in the future", value)
		}
		return &Window{date.Unix(), now.Unix(), "Since " + value}, nil
	}

	var span time.Duration
	if strings.HasSuffix(value, "d") || strings.HasSuffix(value, "w") {
		unit := 24 * time.Hour
		if strings.HasSuffix(value, "w") {
			unit *= 7
		}
		n, err := strconv.ParseUint(value[:len(value)-1], 10, 64)
		if err == nil && n <= uint64((1<<63-1)/unit) {
			span = time.Duration(n) * unit
		}
	} else if d, err := time.ParseDuration(value); err == nil {
		span = d
	}
	if span <= 0 || span%time.Second != 0 {
		return nil, fmt.Errorf("expected a positive interval (24h, 7d, 2w) or YYYY-MM-DD")
	}
	return &Window{now.Add(-span).Unix(), now.Unix(), "Last " + value}, nil
}

// Previous ends one second before the current window. Both endpoints
// count, so even a report starting at the current second has a comparison.
func (w Window) Previous() *Window {
	end := w.Start - 1
	return &Window{Start: end - (w.End - w.Start), End: end}
}
