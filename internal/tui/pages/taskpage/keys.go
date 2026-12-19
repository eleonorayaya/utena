package taskpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back, Approve, SendBack, Edit, Down, Up, Open, Diff, Goal, Blocker, Unblocks, Notes key.Binding }

func defaultKeys() keys {
	return keys{
		Back: keymap.Bind("esc", "back", "esc", "b"), Approve: keymap.Bind("a", "approve", "a"), SendBack: keymap.Bind("s", "send back", "s"),
		Edit: keymap.Bind("e", "edit", "e"),
		Down: keymap.Bind("j", "down", "j", "down"), Up: keymap.Bind("k", "up", "k", "up"), Open: keymap.Bind("enter", "open", "enter"), Diff: keymap.Bind("d", "diff", "d"), Goal: keymap.Bind("u", "goal", "u"),
		Blocker: keymap.Bind("<", "blocked by", "<"), Unblocks: keymap.Bind(">", "unblocks", ">"), Notes: keymap.Bind("m", "notes", "m"),
	}
}
