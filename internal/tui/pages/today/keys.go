package today

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Down, Up, Open, Next, NewGoal key.Binding }

func defaultKeys() keys {
	return keys{
		Down:    keymap.Bind("j", "down", "j", "down"),
		Up:      keymap.Bind("k", "up", "k", "up"),
		Open:    keymap.Bind("enter", "open", "enter"),
		Next:    keymap.Bind("n", "next that needs you", "n"),
		NewGoal: keymap.Bind("N", "new goal", "N"),
	}
}
