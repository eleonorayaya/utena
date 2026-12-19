package agentpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Answer, Message, Back key.Binding }

func defaultKeys() keys {
	return keys{
		Answer:  keymap.Bind("1-4", "answer", "1", "2", "3", "4"),
		Message: keymap.Bind("m", "message", "m"),
		Back:    keymap.Bind("esc", "back", "esc", "b"),
	}
}
