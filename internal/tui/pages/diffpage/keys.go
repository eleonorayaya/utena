package diffpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back, Next, Prev, NextHunk, PrevHunk, PageUp, PageDown, Retry key.Binding }

func defaultKeys() keys {
	return keys{
		Back:     keymap.Bind("esc", "back", "esc", "b"),
		Next:     keymap.Bind("n", "next file", "n", "tab"),
		Prev:     keymap.Bind("p", "previous file", "p", "shift+tab"),
		NextHunk: keymap.Bind("]c", "next hunk"),
		PrevHunk: keymap.Bind("[c", "previous hunk"),
		PageUp:   keymap.Bind("pgup", "scroll up", "pgup", "ctrl+u"),
		PageDown: keymap.Bind("pgdn", "scroll down", "pgdown", "ctrl+d"),
		Retry:    keymap.Bind("r", "retry", "r"),
	}
}
