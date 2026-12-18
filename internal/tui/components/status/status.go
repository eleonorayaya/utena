// Package status draws the state of a work item: a glyph in the colour of its role, then the word. The word is
// always drawn, so NO_COLOR (a plain theme) loses the colour and nothing else.
package status

import (
	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Kind is one state of the design.
type Kind int

const (
	Open Kind = iota
	Needs
	Progress
	Done
	Blocked
	SentBack
	External
	Paused
)

type look struct {
	glyph, word string
	role        theme.Role
}

var looks = map[Kind]look{
	Open:     {"○", "open", theme.RoleTextMuted},
	Needs:    {"◆", "needs you", theme.RoleNeeds},
	Progress: {"◐", "in progress", theme.RoleProgress},
	Done:     {"✓", "done", theme.RoleDone},
	Blocked:  {"!", "blocked", theme.RoleBlocked},
	SentBack: {"↺", "sent back", theme.RoleSentBack},
	External: {"↗", "external", theme.RoleExternal},
	Paused:   {"‖", "paused", theme.RoleTextFaint},
}

// Of is the kind a work item shows by itself: closed, awaiting approval (Done set), blocked, in progress, else
// open. The item does not say it was sent back, waits on something external or is paused: a caller that knows
// passes that Kind itself.
func Of(it api.WorkItem) Kind {
	switch {
	case it.Status == "closed":
		return Done
	case it.Done:
		return Needs
	case it.Status == "blocked":
		return Blocked
	case it.Status == "in_progress":
		return Progress
	}
	return Open
}

// Word is the state in words, as View ends.
func (k Kind) Word() string { return looks[k].word }

// Glyph is the glyph alone in its role colour, for a place too narrow for the word.
func Glyph(t *theme.Theme, k Kind) string {
	l := looks[k]
	return t.Fg(l.role).Render(l.glyph)
}

// View is the glyph in its role colour, a space, then the word in the muted colour (faint for paused).
func View(t *theme.Theme, k Kind) string {
	word := theme.RoleTextMuted
	if k == Paused {
		word = theme.RoleTextFaint
	}
	return Glyph(t, k) + " " + t.Fg(word).Render(looks[k].word)
}
