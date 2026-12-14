package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
)

// HelpSection is a titled list of keys in the ? overlay; each group is separated from the next by nothing,
// the groups only organise the page's own FullHelp.
type HelpSection struct {
	Title  string
	Groups [][]key.Binding
}

// HelpOverlay is the body of the ? overlay: the sections of keys, then a theme warning if there is one.
type HelpOverlay struct {
	Sections []HelpSection
	Warning  string
}

// View draws the overlay; each line is fitted to width.
func (o HelpOverlay) View(t *Theme, width int) string {
	var b strings.Builder
	for _, s := range o.Sections {
		var rows []string
		for _, g := range s.Groups {
			for _, kb := range g {
				if !kb.Enabled() {
					continue
				}
				h := kb.Help()
				rows = append(rows, "  "+t.Fg(RoleText).Render(padRight(h.Key, 8))+t.Fg(RoleTextSecondary).Render(h.Desc))
			}
		}
		if len(rows) == 0 {
			continue
		}
		b.WriteString(t.Bold(RoleTextStrong).Render(s.Title) + "\n\n")
		for _, r := range rows {
			b.WriteString(fit(r, width) + "\n")
		}
		b.WriteString("\n")
	}
	if o.Warning != "" {
		b.WriteString(fit(t.Fg(RoleSentBack).Render("!")+" "+t.Fg(RoleTextSecondary).Render(o.Warning), width) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func padRight(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s + " "
}
