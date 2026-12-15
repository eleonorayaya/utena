// Package news is the What's new overlay: the changes in this build of the TUI, one per paragraph. It closes on
// its Close key.
package news

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Release is one set of changes. Change ID whenever Items change: the header shows its hint until the release
// with that ID has been read.
type Release struct {
	ID    string
	Items []string
}

// Notes are what's new in this build of the TUI.
var Notes = Release{
	ID: "frame-1",
	Items: []string{
		"A calmer layout: one centred column, a short key bar, all keys under ?",
		"What's new: the header says so while something is unread, and W lists it",
	},
}

// Model is the overlay for a release. Close is the key that closes it.
type Model struct {
	Release Release
	Close   key.Binding
	width   int
}

// New is the overlay for a release.
func New(r Release, closeKey key.Binding) Model { return Model{Release: r, Close: closeKey} }

// Keys are the keys of the key bar while the overlay is open.
func (m Model) Keys() keymap.KeyMap { return keymap.PageKeys{Short: []key.Binding{m.Close}} }

// Update takes the width from a tea.WindowSizeMsg and closes on the Close key; every other key is swallowed.
func (m Model) Update(msg tea.Msg) (common.Overlay, common.Action) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyPressMsg:
		if key.Matches(msg, m.Close) {
			return m, common.Action{Close: true}
		}
	}
	return m, common.Action{}
}

// View draws the title and the items, each wrapped to the width with later lines indented under the text.
func (m Model) View(t *theme.Theme) string {
	var b strings.Builder
	b.WriteString(t.Bold(theme.RoleTextStrong).Render("What’s new") + "\n\n")
	for _, item := range m.Release.Items {
		lines := strings.Split(ansi.Wrap(item, max(m.width-2, 1), ""), "\n")
		for i, l := range lines {
			lead := "  "
			if i == 0 {
				lead = t.Fg(theme.RoleNew).Render("✦") + " "
			}
			b.WriteString(lead + t.Fg(theme.RoleText).Render(l) + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
