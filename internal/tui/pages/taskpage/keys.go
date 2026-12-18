package taskpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back, Approve key.Binding }

func defaultKeys() keys {
	return keys{Back: keymap.Bind("esc", "back", "esc", "b"), Approve: keymap.Bind("a", "approve", "a")}
}
