// Package scroll is a page-sized viewport that scrolls with pgup/pgdn and ctrl+u/ctrl+d and keeps a selection in view.
package scroll

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

// context is how many lines past the selection Layout tries to keep in view.
const context = 2

// Selection is the part of the content a page wants kept in view: the lines From to To (0-based, inclusive) of the
// item identified by ID. Last is true for the last item, which shows the content to its end. An empty ID selects nothing.
type Selection struct {
	ID       string
	From, To int
	Last     bool
}

// Model is the scrolling viewport of a page.
type Model struct {
	view   viewport.Model
	up     key.Binding
	down   key.Binding
	follow bool
	seen   string
}

// New is a scroll model that follows the selection until the first resize or Follow says otherwise.
func New() Model {
	return Model{
		view:   viewport.New(),
		up:     keymap.Bind("pgup", "scroll up", "pgup", "ctrl+u"),
		down:   keymap.Bind("pgdn", "scroll down", "pgdown", "ctrl+d"),
		follow: true,
	}
}

// Keys are the page keys, for the page's key help.
func (m Model) Keys() []key.Binding { return []key.Binding{m.up, m.down} }

// Follow makes the next Layout bring the selection into view even if it is the one already seen.
func (m *Model) Follow() { m.follow = true }

// Update resizes the viewport on a window size message and scrolls a page on a page key; it reports whether a key was
// a page key.
func (m *Model) Update(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.view.SetWidth(msg.Width)
		m.view.SetHeight(max(msg.Height, 1))
		m.follow = true
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, m.up):
			m.view.PageUp()
			return true
		case key.Matches(msg, m.down):
			m.view.PageDown()
			return true
		}
	}
	return false
}

// Layout sets the content and, when sel is a different item than the last one seen or Follow was called, scrolls
// the least that brings sel into view.
func (m *Model) Layout(content string, sel Selection) {
	m.view.SetContent(content)
	if sel.ID == "" || (!m.follow && sel.ID == m.seen) {
		return
	}
	m.follow, m.seen = false, sel.ID
	h, total := m.view.Height(), strings.Count(content, "\n")+1
	if h <= 0 {
		return
	}
	end := min(sel.To+context, total-1)
	if sel.Last {
		end = total - 1
	}
	switch {
	case sel.From < m.view.YOffset():
		m.view.SetYOffset(sel.From)
	case end >= m.view.YOffset()+h:
		m.view.SetYOffset(min(end-h+1, sel.From))
	}
}

// View is the visible part of the content.
func (m Model) View() string { return m.view.View() }
