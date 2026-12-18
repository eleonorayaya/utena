package scroll

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

const context = 2

type Selection struct {
	ID       string
	From, To int
	Last     bool
}

type Model struct {
	view   viewport.Model
	up     key.Binding
	down   key.Binding
	follow bool
	seen   string
}

func New() Model {
	return Model{
		view:   viewport.New(),
		up:     keymap.Bind("pgup", "scroll up", "pgup", "ctrl+u"),
		down:   keymap.Bind("pgdn", "scroll down", "pgdown", "ctrl+d"),
		follow: true,
	}
}

func (m Model) Keys() []key.Binding { return []key.Binding{m.up, m.down} }

func (m *Model) Follow() { m.follow = true }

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

func (m Model) View() string { return m.view.View() }
