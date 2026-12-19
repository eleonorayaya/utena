// Package thread draws one comment thread as rows of text: who wrote it and what state it is in, the text and the
// replies, or one folded row for a resolved thread. The reader and the diff page draw their threads with it, each in
// its own Look.
package thread

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Look is how a thread is drawn. The zero Look is the reader's: a heading with its states in brackets and a fold
// that is one muted row. With Bar every row has a faint bar down its left edge (a sent thread "│", a draft "┆"),
// the heading names a draft "draft · not sent", an outdated thread quotes the lines it was on, and the fold is a
// faint row marked with a tick. With Bar, Lines names the lines the thread is on after its heading ("lines 8-9"), and
// Nest sets the replies in two cells under the text.
type Look struct {
	Bar   bool
	Lines string
	Nest  bool
}

// Lines are the rows of the thread c in w cells. A folded thread is one row. Outdated marks a thread as one with no
// lines in the version shown.
func Lines(t *theme.Theme, c api.Comment, w int, look Look, folded, outdated bool) []string {
	bar, pad := "", 0
	if look.Bar {
		bar, pad = "│", 2
		if !c.Sent {
			bar = "┆"
		}
	}
	w = max(w-pad, 1)
	row := func(r theme.Role, s string) string { // a role of "" leaves the text as it is
		switch {
		case r == "":
		case look.Bar && r == theme.RoleTextSecondary:
			s = t.Bold(r).Render(s)
		default:
			s = t.Fg(r).Render(s)
		}
		if bar == "" {
			return s
		}
		return t.Fg(theme.RoleTextFaint).Render(bar) + " " + s
	}
	head := "#" + strconv.Itoa(c.Number) + " " + c.Author
	if folded {
		first := strings.SplitN(c.Body, "\n", 2)[0]
		if look.Bar {
			return []string{row(theme.RoleTextFaint, ansi.Truncate("✓ "+head+" resolved in v"+strconv.Itoa(c.Resolved.In)+" · "+first, w, "…"))}
		}
		return []string{row(theme.RoleTextMuted, ansi.Truncate(head+" [resolved in v"+strconv.Itoa(c.Resolved.In)+"] "+first, w, "…"))}
	}
	role := theme.RoleMark
	if !c.Sent {
		role = theme.RoleSentBack
	}
	if look.Bar {
		role = theme.RoleTextSecondary // the author is not a colour of its own, "you" included
		if !c.Sent {
			head = "draft · not sent"
			role = theme.RoleSentBack
		}
		if outdated {
			head += " · outdated"
		}
		if look.Lines != "" {
			head += "  " + look.Lines
		}
	} else {
		var tags []string
		if !c.Sent {
			tags = append(tags, "draft")
		}
		if c.Outdated {
			tags = append(tags, "outdated")
		}
		if c.Resolved != nil {
			tags = append(tags, "resolved")
		}
		if len(tags) > 0 {
			head += " [" + strings.Join(tags, ", ") + "]"
		}
	}
	var out []string
	add := func(r theme.Role, s string, indent int) {
		for _, l := range strings.Split(ansi.Wrap(s, max(w-indent, 1), ""), "\n") {
			out = append(out, row(r, strings.Repeat(" ", indent)+l))
		}
	}
	add(role, head, 0)
	if look.Bar && outdated && c.Quote != "" {
		add(theme.RoleTextFaint, c.Quote, 0)
	}
	add("", c.Body, 0)
	nest := 0
	if look.Bar && look.Nest {
		nest = 2
	}
	for _, r := range c.Replies {
		add("", "↳ "+r.Author+": "+r.Body, nest)
	}
	return out
}
