// Package day provides calendar-date helpers. A date is represented as a
// time.Time at midnight UTC so that day arithmetic is never affected by
// time zones or DST.
package day

import (
	"fmt"
	"time"
)

// Layout is the canonical date format used for storage and flags.
const Layout = "2006-01-02"

// KST is Korea Standard Time. Korea has no DST, so a fixed zone is enough.
// "Today" is determined in KST because the weather forecast dates are KST.
var KST = time.FixedZone("KST", 9*60*60)

// Of returns the calendar date of t (in t's own location) as midnight UTC.
func Of(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Today returns today's date in KST.
func Today() time.Time { return Of(time.Now().In(KST)) }

// Parse parses a YYYY-MM-DD date.
func Parse(s string) (time.Time, error) {
	t, err := time.Parse(Layout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q (want YYYY-MM-DD)", s)
	}
	return t, nil
}

// Format formats a date as YYYY-MM-DD.
func Format(t time.Time) string { return t.Format(Layout) }

// Short formats a date for display, e.g. "Dec 8 (Tue)".
func Short(t time.Time) string { return t.Format("Jan 2 (Mon)") }

// Add returns the date n days after t.
func Add(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) }

// Between returns the number of days from a to b (b - a).
func Between(a, b time.Time) int {
	return int(Of(b).Sub(Of(a)).Hours() / 24)
}
