package agentpage

import (
	"regexp"
	"strings"
)

// Option is one numbered answer of a dialog on the agent's screen.
type Option struct {
	Number, Label string
}

var optionLine = regexp.MustCompile(`^\s*(?:[❯>›»]\s*)?([1-9])[.)]\s+(\S.*?)\s*$`)

// MaxOptions is how many answers the page offers: the keys 1 to 4.
const MaxOptions = 4

// Options are the answers 1, 2, ... (at most MaxOptions) listed on consecutive lines of the screen, taking the last
// such list, and the screen above it. Without a list it returns none and the whole screen.
func Options(screen string) ([]Option, string) {
	lines := strings.Split(screen, "\n")
	at, found := -1, []Option(nil)
	for i := range lines {
		var opts []Option
		for j := i; j < len(lines) && len(opts) < MaxOptions; j++ {
			m := optionLine.FindStringSubmatch(lines[j])
			if m == nil || m[1] != string(rune('1'+len(opts))) {
				break
			}
			opts = append(opts, Option{Number: m[1], Label: m[2]})
		}
		if len(opts) > 0 {
			at, found = i, opts
		}
	}
	if at < 0 {
		return nil, screen
	}
	return found, strings.Join(lines[:at], "\n")
}
