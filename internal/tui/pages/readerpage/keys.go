package readerpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back, Older, Newer key.Binding }

func defaultKeys() keys {
	return keys{
		Back:  keymap.Bind("esc", "back", "esc"),
		Older: keymap.Bind("[", "older version", "["),
		Newer: keymap.Bind("]", "newer version", "]"),
	}
}
