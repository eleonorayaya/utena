// Package format is the text helpers of the TUI: ages, dates. Pure functions; it imports nothing from
// internal/tui.
package format

import (
	"fmt"
	"time"
)

// Age is a short age: 12m, 3h, 2d.
func Age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// SinceText is when the person was last here: a clock time today or yesterday, else the date.
func SinceText(since, now time.Time) string {
	since = since.In(now.Location())
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case !since.Before(today):
		return since.Format("15:04")
	case !since.Before(today.AddDate(0, 0, -1)):
		return since.Format("15:04") + " yesterday"
	}
	return since.Format("Mon 2 Jan")
}
