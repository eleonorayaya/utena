package tui

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
)

// KeyMap is what a page returns from Keys: ShortHelp feeds the key bar, FullHelp the ? overlay.
type KeyMap = help.KeyMap

// Bind is a key binding: it fires on any of keys and is listed as helpKey with the description desc.
func Bind(helpKey, desc string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(helpKey, desc))
}

// PageKeys is the plain KeyMap: the keys of the key bar and the groups of the ? overlay.
type PageKeys struct {
	Short []key.Binding
	Full  [][]key.Binding
}

func (k PageKeys) ShortHelp() []key.Binding  { return k.Short }
func (k PageKeys) FullHelp() [][]key.Binding { return k.Full }

// NoKeys is the KeyMap of a page with no keys of its own.
var NoKeys KeyMap = PageKeys{}

// GlobalKeys are the keys of the frame, on every page.
type GlobalKeys struct {
	// Help opens the ? overlay; HelpClose closes it.
	Help      key.Binding
	HelpClose key.Binding
	Quit      key.Binding
	ForceQuit key.Binding
}

// DefaultGlobalKeys are the frame's keys.
func DefaultGlobalKeys() GlobalKeys {
	return GlobalKeys{
		Help:      Bind("?", "more", "?"),
		HelpClose: Bind("?", "close", "?", "esc"),
		Quit:      Bind("q", "quit", "q"),
		ForceQuit: Bind("ctrl+c", "quit", "ctrl+c"),
	}
}

// ShortHelp is the key bar's tail on a page.
func (g GlobalKeys) ShortHelp() []key.Binding { return []key.Binding{g.Help} }

// FullHelp is the "Everywhere" section of the ? overlay.
func (g GlobalKeys) FullHelp() [][]key.Binding {
	help := g.Help
	help.SetHelp("?", "show or hide all keys")
	return [][]key.Binding{{help, g.Quit, g.ForceQuit}}
}

// overlayKeys is the key bar while the ? overlay is open.
func (g GlobalKeys) overlayKeys() []key.Binding { return []key.Binding{g.HelpClose, g.Quit} }
