package opencode

import (
	"regexp"
	"strings"
)

const (
	StateIdle    = "idle"
	StateWorking = "working"
	StateBlocked = "blocked"
	StateError   = "error"

	KindPermission = "permission"
	KindQuestion   = "question"

	promptMark      = "› "
	boxMark         = "┃"
	idleFooter      = "ctrl+p menu"
	workingFooter   = "interrupt"
	permissionTitle = "Permission required"
	permissionKeys  = "esc reject"
	questionTitle   = "Questions"
	questionKeys    = "esc dismiss"
	dialogLines     = 8
)

var (
	trailerPattern = regexp.MustCompile(`^\S.* · .+ · \d+(\.\d+)?(ms|s|m|h)( \d+(\.\d+)?(s|m))?$`)
	escapePattern  = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")
)

// ParseScreen reads the state of an OpenCode mini pane from a plain capture. A screen it does
// not know gives an empty State.
func ParseScreen(plain string) Update {
	lines := nonEmpty(strings.Split(plain, "\n"))
	if len(lines) == 0 {
		return Update{}
	}
	if u, ok := dialog(lines); ok {
		return u
	}
	last := lines[len(lines)-1]
	switch {
	case strings.Contains(last, workingFooter):
		return Update{State: StateWorking}
	case strings.Contains(last, idleFooter):
		return Update{State: StateIdle}
	}
	return Update{}
}

func dialog(lines []string) (Update, bool) {
	from := max(0, len(lines)-dialogLines)
	for i := len(lines) - 1; i >= from; i-- {
		var kind, title string
		switch {
		case strings.Contains(lines[i], permissionKeys):
			kind, title = KindPermission, permissionTitle
		case strings.Contains(lines[i], questionKeys):
			kind, title = KindQuestion, questionTitle
		default:
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if !strings.Contains(lines[j], title) {
				continue
			}
			return Update{State: StateBlocked, Kind: kind, Msg: dialogMsg(kind, lines[j+1:i])}, true
		}
	}
	return Update{}, false
}

func dialogMsg(kind string, body []string) string {
	if kind == KindQuestion {
		if len(body) == 0 {
			return ""
		}
		return strings.TrimSpace(body[0])
	}
	var parts []string
	for _, line := range body {
		if strings.HasPrefix(strings.TrimSpace(line), "Allow once") {
			break
		}
		parts = append(parts, strings.TrimSpace(line))
	}
	return strings.Join(parts, " ")
}

func nonEmpty(lines []string) []string {
	var out []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			out = append(out, strings.TrimRight(line, " "))
		}
	}
	return out
}

// PromptCount is how many prompts the screen shows: each submitted prompt is echoed as a line
// starting "› ".
func PromptCount(plain string) int {
	n := 0
	for _, line := range strings.Split(plain, "\n") {
		if strings.HasPrefix(line, promptMark) {
			n++
		}
	}
	return n
}

// turn finds the last prompt echo of the screen and the lines after it: start is the first line
// after the echo of prompt, end the line of the trailer (-1 when there is none).
func turn(lines []string, prompt string) (start, end int, ok bool) {
	echo := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], promptMark) {
			echo = i
			break
		}
	}
	if echo < 0 {
		return 0, 0, false
	}
	want := squeeze(prompt)
	got := squeeze(strings.TrimPrefix(lines[echo], promptMark))
	start = echo + 1
	if want == "" {
		for start < len(lines) && strings.TrimSpace(lines[start]) != "" {
			start++
		}
	}
	for want != "" && got != want && start < len(lines) {
		next := got + squeeze(lines[start])
		if !strings.HasPrefix(want, next) {
			break
		}
		got = next
		start++
	}
	end = -1
	for i := start; i < len(lines); i++ {
		if trailerPattern.MatchString(lines[i]) {
			end = i
			break
		}
	}
	return start, end, true
}

func squeeze(s string) string {
	return strings.Join(strings.Fields(s), "")
}

// LastReply is the text of the reply to the last prompt of a plain capture: what lies between the
// echo of prompt and the trailer line "AGENT · MODEL · DURATION". It is empty when the turn has no
// trailer, as in history replayed after a resume.
func LastReply(plain, prompt string) string {
	lines := strings.Split(plain, "\n")
	start, end, ok := turn(lines, prompt)
	if !ok || end < 0 {
		return ""
	}
	return strings.Trim(strings.Join(lines[start:end], "\n"), "\n")
}

// TurnError is the message of an error that ended the last turn of a vt capture: the reply lines
// drawn bold red. It is empty when the turn did not fail.
func TurnError(vt, prompt string) string {
	raw := strings.Split(vt, "\n")
	lines := make([]string, len(raw))
	for i, line := range raw {
		lines[i] = escapePattern.ReplaceAllString(line, "")
	}
	start, end, ok := turn(lines, prompt)
	if !ok {
		return ""
	}
	if end < 0 {
		end = len(lines)
		for i := start; i < len(lines); i++ {
			if strings.HasPrefix(lines[i], boxMark) {
				end = i
				break
			}
		}
	}
	var msg []string
	for i := start; i < end; i++ {
		if strings.Contains(raw[i], "\x1b[1m") && strings.Contains(raw[i], "\x1b[38;5;1m") {
			msg = append(msg, strings.TrimSpace(lines[i]))
		}
	}
	return strings.Join(msg, " ")
}
