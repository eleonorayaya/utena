package diffpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back, Next, Prev, Retry key.Binding }

func defaultKeys() keys {
	return keys{
		Back:  keymap.Bind("esc", "back", "esc", "b"),
		Next:  keymap.Bind("n", "next file", "n", "tab"),
		Prev:  keymap.Bind("p", "previous file", "p", "shift+tab"),
		Retry: keymap.Bind("r", "retry", "r"),
	}
}
