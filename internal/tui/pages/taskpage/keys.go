package taskpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Prev, Next, Back key.Binding }

func defaultKeys() keys {
	return keys{
		Prev: keymap.Bind("<", "previous task", "<"),
		Next: keymap.Bind(">", "next task", ">"),
		Back: keymap.Bind("esc", "back", "esc", "b"),
	}
}
