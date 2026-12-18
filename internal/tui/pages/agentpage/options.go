package agentpage

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Option is one numbered answer of a dialog on the agent's screen.
type Option struct {
	Number, Label string
}

var optionLine = regexp.MustCompile(`^[\s│┃|]*([❯>›»])?\s*([1-9])[.)]\s+(.*?)[\s│┃|]*$`)

// MaxOptions is how many answers the page offers: the keys 1 to 4.
const MaxOptions = 4

// Options are the answers of the dialog on the screen and the screen above it. A dialog is a list whose numbers run
// 1, 2, ... on lines that may have description lines between them, in a box or not, and one of whose lines carries
// the selection marker; the last such list counts, and at most MaxOptions of its answers are returned. A list of
// fewer than two answers is no dialog: it returns none and the whole screen.
func Options(screen string) ([]Option, string) {
	screen = strings.ReplaceAll(ansi.Strip(screen), "\xc2\xa0", " ")
	lines := strings.Split(screen, "\n")
	at, found := -1, []Option(nil)
	for i := range lines {
		if opts, ok := list(lines[i:]); ok {
			at, found = i, opts
		}
	}
	if at < 0 {
		return nil, screen
	}
	return found[:min(len(found), MaxOptions)], strings.Join(lines[:at], "\n")
}

func list(lines []string) ([]Option, bool) {
	var opts []Option
	marked := false
	for _, l := range lines {
		m := optionLine.FindStringSubmatch(l)
		switch {
		case m != nil && m[2] == string(rune('1'+len(opts))):
			opts = append(opts, Option{Number: m[2], Label: m[3]})
			marked = marked || m[1] != ""
		case m != nil && len(opts) > 0:
			return opts, marked && len(opts) >= 2
		case len(opts) == 0:
			return nil, false
		case strings.Trim(l, " \t│┃|") == "":
			return opts, marked && len(opts) >= 2
		}
	}
	return opts, marked && len(opts) >= 2
}
