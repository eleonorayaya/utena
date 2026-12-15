package today

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Next, Prev key.Binding }

func defaultKeys() keys {
	return keys{
		Next: keymap.Bind("j ↓", "next", "j", "down"),
		Prev: keymap.Bind("k ↑", "previous", "k", "up"),
	}
}

func (k keys) keyMap() keymap.KeyMap {
	return keymap.PageKeys{Short: []key.Binding{k.Next, k.Prev}, Full: [][]key.Binding{{k.Next, k.Prev}}}
}
