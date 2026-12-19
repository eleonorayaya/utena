package diffpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct {
	Back, Next, Prev, NextHunk, PrevHunk, Down, Up, Left, Right, Retry, Goal, Tree, Open key.Binding
	Comment, Mark, Edit, Delete, Review                                                        key.Binding
	PhoneBack, PhoneFiles                                                                key.Binding // the key bar's "b back" and "n p file" under phoneWidth
}

func defaultKeys() keys {
	return keys{
		Back:       keymap.Bind("esc", "back", "esc"),
		Next:       keymap.Bind("n", "next file", "n"),
		Prev:       keymap.Bind("p", "previous file", "p"),
		NextHunk:   keymap.Bind("]c", "next hunk"),
		PrevHunk:   keymap.Bind("[c", "previous hunk"),
		Down:       keymap.Bind("j", "next line", "j", "down"),
		Up:         keymap.Bind("k", "previous line", "k", "up"),
		Left:       keymap.Bind("h", "old side", "h", "left"),
		Right:      keymap.Bind("l", "new side", "l", "right"),
		Retry:      keymap.Bind("r", "retry", "r"),
		Goal:       keymap.Bind("u", "goal", "u"),
		Tree:       keymap.Bind("t", "files", "t"),
		Open:       keymap.Bind("enter", "open file", "enter"),
		Comment:    keymap.Bind("c", "comment", "c"),
		Mark:       keymap.Bind("v", "select lines", "v"),
		Edit:       keymap.Bind("e", "edit draft", "e"),
		Delete:     keymap.Bind("d", "delete draft", "d"),
		Review:     keymap.Bind("R", "send review", "R"),
		PhoneBack:  keymap.Bind("b", "back", "b"),
		PhoneFiles: keymap.Bind("n p", "file", "n", "p"),
	}
}
