package diffpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct {
	Back, Next, Prev, NextHunk, PrevHunk, NextFile, PrevFile, Down, Up, Left, Right, Retry, Goal, Tree, Open, Focus key.Binding
	PhoneBack, PhoneFiles                                                                                           key.Binding // the key bar's "b back" and "n p file" under phoneWidth
}

func defaultKeys() keys {
	return keys{
		Back:       keymap.Bind("esc", "back", "esc"),
		Next:       keymap.Bind("n", "next file", "n"),
		Prev:       keymap.Bind("p", "previous file", "p"),
		NextHunk:   keymap.Bind("]c", "next hunk"),
		NextFile:   keymap.Bind("]f", "next file", "]f"),
		PrevFile:   keymap.Bind("[f", "previous file", "[f"),
		PrevHunk:   keymap.Bind("[c", "previous hunk"),
		Down:       keymap.Bind("j", "next line", "j", "down"),
		Up:         keymap.Bind("k", "previous line", "k", "up"),
		Left:       keymap.Act("h", "old side", "h", "left"),
		Right:      keymap.Act("l", "new side", "l", "right"),
		Retry:      keymap.Bind("r", "retry", "r"),
		Goal:       keymap.Bind("u", "goal", "u"),
		Tree:       keymap.Bind("t", "files", "t"),
		Open:       keymap.Bind("enter", "open file", "enter"),
		Focus:      keymap.Bind("tab", "switch side", "tab"),
		PhoneBack:  keymap.Bind("b", "back", "b"),
		PhoneFiles: keymap.Bind("n p", "file", "n", "p"),
	}
}
