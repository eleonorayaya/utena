package readerpage

import (
	"charm.land/bubbles/v2/key"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type keys struct {
	Back, Older, Newer, Select, Mark, Comment, Edit, Delete, Review, Reply, Resolve, Expand, Down, Up, Goal key.Binding
	PhoneBack                                                                                               key.Binding // "b back" under phoneWidth
}

func defaultKeys() keys {
	return keys{
		Back:      keymap.Bind("esc", "back", "esc"),
		Older:     keymap.Bind("[", "older version", "["),
		Newer:     keymap.Bind("]", "newer version", "]"),
		Select:    keymap.Bind("v", "select lines", "v"),
		Mark:      keymap.Bind("v", "start a range", "v"),
		Comment:   keymap.Bind("c", "comment", "c"),
		Edit:      keymap.Bind("e", "edit draft", "e"),
		Delete:    keymap.Bind("d", "delete draft", "d"),
		Review:    keymap.Bind("R", "send review", "R"),
		Reply:     keymap.Bind("r", "reply", "r"),
		Resolve:   keymap.Bind("x", "resolve", "x"),
		Expand:    keymap.Bind("o", "open or fold", "o"),
		Down:      keymap.Bind("j", "next line", "j", "down"),
		Up:        keymap.Bind("k", "previous line", "k", "up"),
		Goal:      keymap.Bind("u", "goal", "u"),
		PhoneBack: keymap.Bind("b", "back", "b"),
	}
}
