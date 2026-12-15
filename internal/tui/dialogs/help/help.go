// Package help is the ? overlay: every key of the page under "Keys", every key of the frame under "Everywhere",
// then a theme warning if there is one. It closes on its Close key and asks the frame to quit on its Quit key.
package help

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Model is the overlay for the key maps of the page and of the frame. Close and Quit are the keys that close it
// and quit the program.
type Model struct {
	Page    keymap.KeyMap
	Global  keymap.KeyMap
	Warning string
	Close   key.Binding
	Quit    key.Binding
	width   int
}

// New is the overlay for the page's and the frame's key maps.
func New(page, global keymap.KeyMap, warning string, closeKey, quit key.Binding) Model {
	return Model{Page: page, Global: global, Warning: warning, Close: closeKey, Quit: quit}
}

// Keys are the keys of the key bar while the overlay is open.
func (m Model) Keys() keymap.KeyMap {
	return keymap.PageKeys{Short: []key.Binding{m.Close, m.Quit}}
}

// Update takes the width from a tea.WindowSizeMsg and answers the keys; every other key is swallowed.
func (m Model) Update(msg tea.Msg) (common.Overlay, common.Action) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, m.Close):
			return m, common.Action{Close: true}
		case key.Matches(msg, m.Quit):
			return m, common.Action{Msg: tea.QuitMsg{}}
		}
	}
	return m, common.Action{}
}

// View draws the overlay; each line is fitted to the width.
func (m Model) View(t *theme.Theme) string {
	var b strings.Builder
	for _, s := range []struct {
		title string
		keys  keymap.KeyMap
	}{{"Keys", m.Page}, {"Everywhere", m.Global}} {
		var rows []string
		for _, g := range s.keys.FullHelp() {
			for _, kb := range g {
				if !kb.Enabled() {
					continue
				}
				h := kb.Help()
				rows = append(rows, "  "+t.Fg(theme.RoleText).Render(layout.PadRight(h.Key, 8))+t.Fg(theme.RoleTextSecondary).Render(h.Desc))
			}
		}
		if len(rows) == 0 {
			continue
		}
		b.WriteString(t.Bold(theme.RoleTextStrong).Render(s.title) + "\n\n")
		for _, r := range rows {
			b.WriteString(layout.Fit(r, m.width) + "\n")
		}
		b.WriteString("\n")
	}
	if m.Warning != "" {
		b.WriteString(layout.Fit(t.Fg(theme.RoleSentBack).Render("!")+" "+t.Fg(theme.RoleTextSecondary).Render(m.Warning), m.width) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
