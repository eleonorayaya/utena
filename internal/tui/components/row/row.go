// Package row is the one look of a selectable row and of a section title: a brand bar and a bold title for the
// selected row, and bold sentence-case titles for sections. Every page draws its rows and sections with it.
package row

import (
	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Mark is the selection bar.
const Mark = "▍"

// Width is the cells that Bar takes: the bar and a space.
const Width = 2

// Bar is the start of a row: the brand selection bar when selected, else blanks of the same width.
func Bar(t *theme.Theme, selected bool) string {
	if selected {
		return t.Fg(theme.RoleBrand).Render(Mark) + " "
	}
	return "  "
}

// MarkedBar is the bar of a row marked for an action: a half block in the mark colour, so a marked row that is
// not under the cursor does not look selected, also with no colour.
const MarkedBar = "▌"

// Marked is the start of a row marked for an action: the half-block bar in the mark colour.
func Marked(t *theme.Theme) string { return t.Fg(theme.RoleMark).Render(MarkedBar) + " " }

// Title is the style of a row's title: bold and strong when selected, else role.
func Title(t *theme.Theme, selected bool, role theme.Role) lipgloss.Style {
	if selected {
		return t.Bold(theme.RoleTextStrong)
	}
	return t.Fg(role)
}

// Section is the title of a section of a page: bold, in sentence case as the caller gives it.
func Section(t *theme.Theme, name string) string {
	return t.Bold(theme.RoleTextStrong).Render(name)
}
