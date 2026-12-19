// Package keybar is the line of keys at the bottom: the short keys of the key maps it is given, each key in
// bold text, its label muted, three spaces between. Disabled bindings and navigation keys (keymap.IsNav) are left out; a bar that does not fit drops keys from
// its end, keeps "? more" and shows an ellipsis where it cut.
package keybar

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the key bar: send it the size, then ask for the View of the key maps.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the short keys of each key map in turn, at most as wide as the last size it was given. Keys are bold,
// their words muted. When the bar must cut, the keys at its end go first and the "? more" key stays.
func (m Model) View(t *theme.Theme, status string, maps ...keymap.KeyMap) string {
	var keys, inOrder []string
	pinned := ""
	for _, km := range maps {
		for _, b := range km.ShortHelp() {
			if !b.Enabled() || keymap.IsNav(b) {
				continue
			}
			h := b.Help()
			s := t.Bold(theme.RoleText).Render(h.Key) + " " + t.Fg(theme.RoleTextMuted).Render(h.Desc)
			inOrder = append(inOrder, s)
			if h.Key == "?" && h.Desc == "more" {
				pinned = s
				continue
			}
			keys = append(keys, s)
		}
	}
	right := ""
	if status != "" {
		right = t.Fg(theme.RoleError).Render(status)
	}
	w0 := m.width
	if right != "" {
		w0 -= ansi.StringWidth(right) + 1
	}
	sep := "   "
	if layout.Narrow(m.width) {
		sep = "  "
	}
	if all := strings.Join(inOrder, sep); ansi.StringWidth(all) <= w0 {
		return layout.Spread(all, right, m.width)
	}
	ellipsis := t.Fg(theme.RoleTextMuted).Render("…")
	tail := ""
	if pinned != "" {
		tail = sep + pinned
	}
	left := ""
	for n := len(keys); n >= 0; n-- {
		left = strings.Join(keys[:n], sep)
		if left != "" {
			left += " "
		}
		left += ellipsis
		if ansi.StringWidth(left+tail) <= w0 {
			break
		}
	}
	left += tail
	return layout.Spread(left, right, m.width)
}
