package goalpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Down, Up, Open, Back, New, Edit, Done, Agent key.Binding }

func defaultKeys() keys {
	return keys{
		Down:  keymap.Bind("j", "down", "j", "down"),
		Up:    keymap.Bind("k", "up", "k", "up"),
		Open:  keymap.Bind("enter", "open", "enter"),
		Back:  keymap.Bind("esc", "back", "esc"),
		New:   keymap.Bind("t", "new task", "t"),
		Edit:  keymap.Bind("e", "edit", "e"),
		Done:  keymap.Bind("d", "mark goal done", "d"),
		Agent: keymap.Bind("a", "new agent", "a"),
	}
}
