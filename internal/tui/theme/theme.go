// Package theme is every colour of the TUI: the roles of the design, the built-in defaults for Sylveon (light)
// and Moonblast (dark), and Theme, which resolves a role to a colour for one mode. It imports nothing else
// from internal/tui. Colour literals live in builtin.go only.
package theme

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/config"
)

// Theme resolves roles to colours for one light or dark mode. With plain set (NO_COLOR) it paints nothing:
// glyphs and bold carry every state.
type Theme struct {
	plain bool
	dark  bool
	c     map[Role]color.Color
}

// New resolves every role: the theme file's value, else the role it borrows from, else the built-in default.
func New(file config.Theme, dark, plain bool) *Theme {
	t := &Theme{plain: plain, dark: dark, c: map[Role]color.Color{}}
	for _, r := range Roles {
		t.resolve(file, r, 0)
	}
	return t
}

func (t *Theme) resolve(file config.Theme, r Role, depth int) color.Color {
	if c, ok := t.c[r]; ok {
		return c
	}
	if given, ok := file.Tokens[string(r)]; ok {
		if hex := pickHalf(given, t.dark); hex != "" {
			c := lipgloss.Color(hex)
			t.c[r] = c
			return c
		}
	}
	if from, ok := fallbackRole[r]; ok && depth < 4 {
		if _, inFile := file.Tokens[string(from)]; inFile || depth == 0 {
			if hex := pickHalf(file.Tokens[string(from)], t.dark); hex != "" {
				c := lipgloss.Color(hex)
				t.c[r] = c
				return c
			}
		}
	}
	c := lipgloss.Color(pickHalf(builtin[r], t.dark))
	t.c[r] = c
	return c
}

func pickHalf(c config.ThemeColor, dark bool) string {
	if dark {
		return c.Dark
	}
	return c.Light
}

// Dark reports whether the dark half of the theme is in use.
func (t *Theme) Dark() bool { return t.dark }

// Plain reports whether colour is off.
func (t *Theme) Plain() bool { return t.plain }

// Color is a role's colour.
func (t *Theme) Color(r Role) color.Color { return t.c[r] }

// Fg is a style with the role as its foreground; plain themes get an unpainted style.
func (t *Theme) Fg(r Role) lipgloss.Style {
	if t.plain {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(t.c[r])
}

// Bold is bold text in the role's colour.
func (t *Theme) Bold(r Role) lipgloss.Style { return t.Fg(r).Bold(true) }

// Selected is text in the selection: strong text on the selection background, reversed in a plain theme. A
// visual selection and a range of lines in the reader use it. The diff page has no range selection yet.
func (t *Theme) Selected() lipgloss.Style {
	if t.plain {
		return lipgloss.NewStyle().Reverse(true)
	}
	return lipgloss.NewStyle().Foreground(t.c[RoleTextStrong]).Background(t.c[RoleBgSelected])
}

// Filled is a label on a filled background: the one primary action of a screen.
func (t *Theme) Filled(bg, fg Role) lipgloss.Style {
	if t.plain {
		return lipgloss.NewStyle().Bold(true)
	}
	return lipgloss.NewStyle().Background(t.c[bg]).Foreground(t.c[fg]).Bold(true)
}
