package goalpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Down, Up, Back key.Binding }

func defaultKeys() keys {
	return keys{
		Down: keymap.Bind("j", "down", "j", "down"),
		Up:   keymap.Bind("k", "up", "k", "up"),
		Back: keymap.Bind("esc", "back", "esc"),
	}
}
