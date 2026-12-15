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
	// News opens What's new; NewsClose closes it.
	News      key.Binding
	NewsClose key.Binding
	Quit      key.Binding
	ForceQuit key.Binding
}

// DefaultGlobalKeys are the frame's keys.
func DefaultGlobalKeys() GlobalKeys {
	return GlobalKeys{
		Help:      keymap.Bind("?", "more", "?"),
		HelpClose: keymap.Bind("?", "close", "?", "esc"),
		News:      keymap.Bind("W", "what’s new", "W"),
		NewsClose: keymap.Bind("W", "close", "W", "esc"),
		Quit:      keymap.Bind("q", "quit", "q"),
		ForceQuit: keymap.Bind("ctrl+c", "quit", "ctrl+c"),
	}
}

// ShortHelp is the key bar's tail on a page.
func (g GlobalKeys) ShortHelp() []key.Binding { return []key.Binding{g.Help} }

// FullHelp is the "Everywhere" section of the ? overlay.
func (g GlobalKeys) FullHelp() [][]key.Binding {
	help := g.Help
	help.SetHelp("?", "show or hide all keys")
	return [][]key.Binding{{help, g.News, g.Quit, g.ForceQuit}}
}
