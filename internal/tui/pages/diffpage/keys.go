package diffpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back, Next, Prev, NextHunk, PrevHunk, Down, Up, Retry key.Binding }

func defaultKeys() keys {
	return keys{
		Back:     keymap.Bind("esc", "back", "esc"),
		Next:     keymap.Bind("n", "next file", "n"),
		Prev:     keymap.Bind("p", "previous file", "p"),
		NextHunk: keymap.Bind("]c", "next hunk"),
		PrevHunk: keymap.Bind("[c", "previous hunk"),
		Down:     keymap.Bind("j", "next line", "j", "down"),
		Up:       keymap.Bind("k", "previous line", "k", "up"),
		Retry:    keymap.Bind("r", "retry", "r"),
	}
}
