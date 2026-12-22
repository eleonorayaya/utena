package goalspage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct{ Down, Up, Open, Agent, Close, Closed, Back key.Binding }

func defaultKeys() keys {
	return keys{
		Down:   keymap.Bind("j", "down", "j", "down"),
		Up:     keymap.Bind("k", "up", "k", "up"),
		Open:   keymap.Bind("enter", "open", "enter"),
		Agent:  keymap.Bind("w", "start work", "w"),
		Close:  keymap.Bind("x", "close", "x"),
		Closed: keymap.Bind("c", "show closed", "c"),
		Back:   keymap.Bind("esc", "back", "esc"),
	}
}
