package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Release is one set of changes the person has not seen yet. Bump ID whenever Items change: the frame shows
// the hint until the release with that ID has been read.
type Release struct {
	ID    string
	Items []string
}

// Notes are what's new in this build of the TUI.
var Notes = Release{
	ID: "frame-1",
	Items: []string{
		"A calmer layout: one centred column, a short key bar, all keys under ?",
		"Today: what changed since you were last here, and what is in progress",
	},
}

// NewsStore remembers which release was read, so reading it clears the hint.
type NewsStore struct {
	// Seen is the ID of the last release read; "" when none was.
	Seen string
	// MarkSeen stores id; nil keeps it only for this run.
	MarkSeen func(id string)
}

func (m *Model) notes() Release {
	if m.opts.Notes != nil {
		return *m.opts.Notes
	}
	return Notes
}

// hasNews reports whether there is a release to read at all.
func (m *Model) hasNews() bool { return len(m.notes().Items) > 0 }

// unseenNews reports whether the release has not been read yet.
func (m *Model) unseenNews() bool {
	n := m.notes()
	return len(n.Items) > 0 && n.ID != m.seen
}

// openNews shows What's new and, the first time, records that it was read.
func (m *Model) openNews() tea.Cmd {
	m.news = true
	if !m.unseenNews() {
		return nil
	}
	n := m.notes()
	m.seen = n.ID
	mark := m.opts.News.MarkSeen
	if mark == nil {
		return nil
	}
	return func() tea.Msg {
		mark(n.ID)
		return nil
	}
}

func (m *Model) newsBody(col int) string {
	t := m.theme
	var b strings.Builder
	b.WriteString(t.Bold(RoleTextStrong).Render("What’s new") + "\n\n")
	for _, item := range m.notes().Items {
		b.WriteString(t.Fg(RoleNew).Render("✦") + " " + t.Fg(RoleText).Render(wrapWords(item, col-2, "  ")) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// wrapWords breaks s into lines of at most w cells, later lines indented.
func wrapWords(s string, w int, indent string) string {
	if w < 8 {
		return s
	}
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		switch {
		case cur == "":
			cur = word
		case len([]rune(cur))+1+len([]rune(word)) <= w:
			cur += " " + word
		default:
			lines = append(lines, cur)
			cur = word
		}
	}
	lines = append(lines, cur)
	return strings.Join(lines, "\n"+indent)
}
