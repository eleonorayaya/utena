package today

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Down, Up, Open, Next, NewGoal, Mark, Approve, SendBack, Clear, Goal key.Binding }

func defaultKeys() keys {
	return keys{
		Down:     keymap.Bind("j", "down", "j", "down"),
		Up:       keymap.Bind("k", "up", "k", "up"),
		Open:     keymap.Bind("enter", "open", "enter", "o"),
		Next:     keymap.Bind("n", "next that needs you", "n"),
		NewGoal:  keymap.Bind("N", "new goal", "N"),
		Mark:     keymap.Bind("space", "select", "space"),
		Approve:  keymap.Bind("a", "approve", "a"),
		SendBack: keymap.Bind("s", "send back", "s"),
		Clear:    keymap.Bind("esc", "clear", "esc"),
		Goal:     keymap.Bind("u", "goal", "u"),
	}
}
