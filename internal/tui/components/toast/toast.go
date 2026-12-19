// Package toast is the band above the key bar: the toasts of the toasts store, centred on a raised background, each
// reason after its text in the error colour. It is empty when there is no toast.
package toast

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the toast band: send it the size, then ask for the View of the toasts store.
type Model struct{ width int }

// Update takes the width from a tea.WindowSizeMsg.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if s, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = s.Width
	}
	return m, nil
}

// View draws the toasts centred on the raised band, at most as wide as the last size it was given. Several that
// do not fit become the count and the first.
func (m Model) View(t *theme.Theme, s toasts.Store) string {
	all := s.All()
	if len(all) == 0 {
		return ""
	}
	room := max(m.width-2, 0) // one cell of band on each side of the words
	if len(all) > 1 && width(all) > room {
		all = []toasts.Toast{{Text: fmt.Sprintf("%d failed: %s", len(all), all[0].Text), Err: all[0].Err}}
	}
	text := all[0].Text
	reason := reasonOf(all[0])
	for _, n := range all[1:] {
		reason += "  " + n.Text + reasonOf(n)
	}
	if ansi.StringWidth(text+reason) > room {
		text = ansi.Truncate(text, room, "…")
		reason = ansi.Truncate(reason, room-ansi.StringWidth(text), "…")
	}
	paint := func(r theme.Role, s string) string {
		st := t.Fg(r)
		if !t.Plain() {
			st = st.Background(t.Color(theme.RoleBgRaised))
		}
		return st.Render(s)
	}
	band := paint(theme.RoleText, " "+text)
	if reason != "" {
		band += paint(theme.RoleError, reason)
	}
	band += paint(theme.RoleText, " ")
	gap := max(m.width-ansi.StringWidth(band), 0)
	return strings.Repeat(" ", gap/2) + layout.Fit(band, m.width)
}

func reasonOf(n toasts.Toast) string {
	if n.Err == nil {
		return ""
	}
	return ": " + n.Err.Error()
}

func width(all []toasts.Toast) int {
	w := 2 * (len(all) - 1)
	for _, n := range all {
		w += ansi.StringWidth(n.Text + reasonOf(n))
	}
	return w
}
