package workspace

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	activityLines = 30
	ruleMinRunes  = 4
	spinnerGlyphs = "·✢✳✶✻✽"
)

var durationPattern = regexp.MustCompile(`\b\d+[hms](?: \d+[hms])*\b`)

// appClaudeCode is the `app` a Claude Code pane reports in its status records.
const appClaudeCode = "claude-code"

func Activity(app, screen string) string {
	lines := strings.Split(screen, "\n")
	if app == appClaudeCode {
		if top, ok := inputBoxTop(lines); ok {
			return claudeActivity(lines[:top])
		}
	}
	return genericActivity(lines)
}

func claudeActivity(lines []string) string {
	lines = lastLines(lines)
	masked := make([]string, len(lines))
	for i, line := range lines {
		line = strings.TrimRight(line, " ")
		trimmed := strings.TrimLeft(line, " ")
		if r, size := utf8.DecodeRuneInString(trimmed); size > 0 && strings.ContainsRune(spinnerGlyphs, r) {
			line = strings.TrimLeft(trimmed[size:], " ")
		}
		masked[i] = durationPattern.ReplaceAllString(line, "#")
	}
	return strings.Join(masked, "\n")
}

func genericActivity(lines []string) string {
	lines = lastLines(lines)
	masked := make([]string, len(lines))
	for i, line := range lines {
		line = strings.Map(dropAnimation, line)
		masked[i] = durationPattern.ReplaceAllString(strings.TrimRight(line, " "), "#")
	}
	return strings.Join(masked, "\n")
}

func dropAnimation(r rune) rune {
	if r >= 0x2800 && r <= 0x28FF || r >= 0x2580 && r <= 0x259F || r >= 0x1FB00 && r <= 0x1FBFF {
		return -1
	}
	return r
}

func lastLines(lines []string) []string {
	if len(lines) > activityLines {
		return lines[len(lines)-activityLines:]
	}
	return lines
}

func inputBoxTop(lines []string) (int, bool) {
	found := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if !isRule(lines[i]) {
			continue
		}
		found++
		if found == 2 {
			return i, true
		}
	}
	return 0, false
}

func isRule(line string) bool {
	line = strings.TrimSpace(line)
	return strings.Count(line, "─") >= ruleMinRunes && strings.Trim(line, "─") == ""
}
