package goalpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Down, Up, Open, Back, New, Edit, Done, Agent, PageUp, PageDown key.Binding }

func defaultKeys() keys {
	return keys{
		Down:   keymap.Bind("j", "down", "j", "down"),
		Up:     keymap.Bind("k", "up", "k", "up"),
		Open:   keymap.Bind("enter", "open", "enter"),
		Back:   keymap.Bind("esc", "back", "esc"),
		New:    keymap.Bind("t", "new task", "t"),
		Edit:   keymap.Bind("e", "edit", "e"),
		Done:   keymap.Bind("d", "mark goal done", "d"),
		Agent:  keymap.Bind("a", "new agent", "a"),
		PageUp: keymap.Bind("pgup", "scroll up", "pgup", "ctrl+u"), PageDown: keymap.Bind("pgdn", "scroll down", "pgdown", "ctrl+d"),
	}
}
