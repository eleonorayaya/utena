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

var navKeys = map[string]bool{
	"j": true, "k": true, "h": true, "l": true, "up": true, "down": true, "left": true, "right": true,
	"pgup": true, "pgdown": true, "ctrl+u": true, "ctrl+d": true,
}

// actKey is a key no message matches: a key press names one key at a time (a terminal sends runes one by one), so
// "act" is never the name of a press. Act adds it to a binding so that IsNav sees a key that is not navigation.
// Never print Binding.Keys(); the help line is the only thing to show.
const actKey = "act"

// Act is Bind for a binding that uses navigation keys but does something more than move the cursor (the diff page's
// h and l choose the side a comment attaches to). The key bar keeps it. Give it at least one navigation key: with
// none, Bind is what you want.
func Act(helpKey, desc string, keys ...string) key.Binding {
	return Bind(helpKey, desc, append(keys[:len(keys):len(keys)], actKey)...)
}

// IsNav reports whether b only moves the cursor or scrolls: it has keys, all of them navigation keys (j/k, h/l,
// arrows, page keys), and it was not made with Act. The key bar leaves these out, since they are a given; the ?
// overlay still lists them.
func IsNav(b key.Binding) bool {
	ks := b.Keys()
	for _, k := range ks {
		if !navKeys[k] {
			return false
		}
	}
	return len(ks) > 0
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
