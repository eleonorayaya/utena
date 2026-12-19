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
	Retry key.Binding
	Pane  key.Binding
	// NoPane drops what opens the pane from the help while the terminal is too narrow to show it.
	NoPane    bool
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
	// Each chord is a line of its own, so none is cut at a narrow width.
	chord := func(second, desc string) key.Binding { return keymap.Bind("g "+second, desc, "g") }
	keys := []key.Binding{help, g.Pane, chord("t", "go to the first page"), chord("g", "go to goals"), chord("p", "go to the parent")}
	if !g.NoPane {
		keys = append(keys, chord("s", "go to the side pane"), chord("a", "go to agents"))
	}
	return [][]key.Binding{append(keys, g.Quit, g.ForceQuit)}
}
