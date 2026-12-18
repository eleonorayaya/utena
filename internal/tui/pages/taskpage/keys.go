package taskpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back, Approve, SendBack, Edit, Down, Up, Open, Diff, PageUp, PageDown key.Binding }

func defaultKeys() keys {
	return keys{
		Back: keymap.Bind("esc", "back", "esc", "b"), Approve: keymap.Bind("a", "approve", "a"), SendBack: keymap.Bind("s", "send back", "s"),
		Edit: keymap.Bind("e", "edit", "e"),
		Down: keymap.Bind("j", "down", "j", "down"), Up: keymap.Bind("k", "up", "k", "up"), Open: keymap.Bind("enter", "open", "enter"), Diff: keymap.Bind("d", "diff", "d"),
		PageUp: keymap.Bind("pgup", "scroll up", "pgup", "ctrl+u"), PageDown: keymap.Bind("pgdn", "scroll down", "pgdown", "ctrl+d"),
	}
}
