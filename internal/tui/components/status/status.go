// Package status is the glyph of a state: ◐ a goal in progress, a spinner frame for a task being worked on, ! for
// one that is blocked, each in its own colour role.
package status

import "github.com/eleonorayaya/utena/internal/tui/theme"

// Kind is a state.
type Kind int

const (
	Progress Kind = iota
	Working
	Blocked
)

// View is the glyph of k in its colour.
func View(t *theme.Theme, k Kind) string {
	var (
		glyph string
		role  theme.Role
	)
	switch k {
	case Working:
		glyph, role = "⠋", theme.RoleWorking
	case Blocked:
		glyph, role = "!", theme.RoleBlocked
	default:
		glyph, role = "◐", theme.RoleProgress
	}
	return t.Fg(role).Render(glyph)
}
