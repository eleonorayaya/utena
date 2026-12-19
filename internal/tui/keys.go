package tui

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

// GlobalKeys are the keys of the frame, on every page.
type GlobalKeys struct {
	// Help opens the ? overlay; HelpClose closes it.
	Help      key.Binding
	HelpClose key.Binding
	Quit      key.Binding
	// Retry reads again what failed to load.
	Retry     key.Binding
	Pane      key.Binding
	GoTo      key.Binding
	ForceQuit key.Binding
}

// DefaultGlobalKeys are the frame's keys.
func DefaultGlobalKeys() GlobalKeys {
	return GlobalKeys{
		Help:      keymap.Bind("?", "more", "?"),
		HelpClose: keymap.Bind("?", "close", "?", "esc"),
		Quit:      keymap.Bind("q", "quit", "q"),
		Retry:     keymap.Bind("r", "retry", "r"),
		Pane:      keymap.Bind("tab", "goals & agents", "tab"),
		GoTo:      keymap.Bind("g", "go to", "g"),
		ForceQuit: keymap.Bind("ctrl+c", "quit", "ctrl+c"),
	}
}

// ShortHelp is the key bar's tail on a page.
func (g GlobalKeys) ShortHelp() []key.Binding { return []key.Binding{g.Help, g.Pane} }

// FullHelp is the "Everywhere" section of the ? overlay.
func (g GlobalKeys) FullHelp() [][]key.Binding {
	help := g.Help
	help.SetHelp("?", "show or hide all keys")
	goTo := g.GoTo
	goTo.SetHelp("g", "go to: t first page, g goals, p parent, s side pane, a agents")
	return [][]key.Binding{{help, g.Pane, goTo, g.Quit, g.ForceQuit}}
}
