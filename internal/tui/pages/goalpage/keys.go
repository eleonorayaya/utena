package goalpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Down, Up, Open, Expand, Fold, Back, New, Edit, Done, Agent, Approve, SendBack, BlockedBy, Unblocks, More key.Binding }

func defaultKeys() keys {
	return keys{
		Down:   keymap.Bind("j", "down", "j", "down"),
		Up:     keymap.Bind("k", "up", "k", "up"),
		Open:   keymap.Bind("enter", "open", "enter"),
		Expand: keymap.Bind("enter", "expand", "enter"),
		Fold:   keymap.Bind("enter", "fold", "enter"),
		Back:   keymap.Bind("esc", "back", "esc", "b"),
		New:    keymap.Bind("t", "new task", "t"),
		Edit:   keymap.Bind("e", "edit", "e"),
		Done:   keymap.Bind("d", "mark goal done", "d"),
		More:   keymap.Bind("m", "full description", "m"),
		Agent:  keymap.Bind("w", "new agent", "w"),

		Approve: keymap.Bind("a", "approve", "a"), SendBack: keymap.Bind("s", "send back", "s"),
		BlockedBy: keymap.Bind("<", "blocked by", "<"), Unblocks: keymap.Bind(">", "unblocks", ">"),
	}
}
