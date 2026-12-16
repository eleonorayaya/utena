package taskpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Back key.Binding }

func defaultKeys() keys { return keys{Back: keymap.Bind("esc", "back", "esc", "b")} }
