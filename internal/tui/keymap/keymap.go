// Package keymap is how the TUI declares keys: key.Binding values, and the KeyMap a page returns so that the
// key bar and the ? overlay are drawn from the same bindings. It imports nothing else from internal/tui.
package keymap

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
