package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/config"
)

// Role is a colour role of the design (design-language.html, Tokens). A theme file names a role by the same
// string; every colour the TUI draws is one of these roles and nothing else.
type Role string

const (
	RoleBg            Role = "bg"
	RoleBgRaised      Role = "bg_raised"
	RoleTextStrong    Role = "text_strong"
	RoleText          Role = "text"
	RoleTextSecondary Role = "text_secondary"
	RoleTextMuted     Role = "text_muted"
	RoleTextFaint     Role = "text_faint"
	RoleBrand         Role = "brand"
	RoleOnBrand       Role = "on_brand"
	RoleNeeds         Role = "needs"
	RoleNew           Role = "new"
	RoleMark          Role = "mark"
	RoleDone          Role = "done"
	RoleProgress      Role = "progress"
	RoleWorking       Role = "working"
	RoleBlocked       Role = "blocked"
	RoleSentBack      Role = "sent_back"
	RoleExternal      Role = "external"
	RoleLink          Role = "link"
	RoleCode          Role = "code"
	RoleHeading       Role = "heading"
	RoleAdded         Role = "added"
	RoleRemoved       Role = "removed"
	RoleModified      Role = "modified"
	RoleError         Role = "error"
	RoleOnError       Role = "on_error"
	RoleCursor        Role = "cursor"
)

// Roles lists every role; config.ThemeTokens must accept each of them.
var Roles = []Role{
	RoleBg, RoleBgRaised, RoleTextStrong, RoleText, RoleTextSecondary, RoleTextMuted, RoleTextFaint,
	RoleBrand, RoleOnBrand, RoleNeeds, RoleNew, RoleMark,
	RoleDone, RoleProgress, RoleWorking, RoleBlocked, RoleSentBack, RoleExternal,
	RoleLink, RoleCode, RoleHeading, RoleAdded, RoleRemoved, RoleModified,
	RoleError, RoleOnError, RoleCursor,
}

// fallbackRole is the role a missing role borrows from before the built-in default is used, so a theme that
// passes only a few tokens still looks consistent.
var fallbackRole = map[Role]Role{
	RoleBgRaised:      RoleBg,
	RoleTextStrong:    RoleText,
	RoleTextSecondary: RoleText,
	RoleTextMuted:     RoleTextSecondary,
	RoleTextFaint:     RoleTextMuted,
	RoleOnBrand:       RoleBg,
	RoleNeeds:         RoleBrand,
	RoleNew:           RoleBrand,
	RoleHeading:       RoleBrand,
	RoleWorking:       RoleDone,
	RoleProgress:      RoleLink,
	RoleExternal:      RoleMark,
	RoleOnError:       RoleBg,
	RoleCursor:        RoleBrand,
}

// builtin holds the only colour literals of the TUI: the defaults used when a theme file does not pass a role.
// Light is Sylveon, dark is Poimandres, as in the design.
var builtin = map[Role]config.ThemeColor{
	RoleBg:            {Light: "#fbeef6", Dark: "#1a1e28"},
	RoleBgRaised:      {Light: "#f6e1ec", Dark: "#222732"},
	RoleTextStrong:    {Light: "#3a1220", Dark: "#d3d5e6"},
	RoleText:          {Light: "#5a2a3a", Dark: "#a6accd"},
	RoleTextSecondary: {Light: "#7d4a52", Dark: "#8a90ac"},
	RoleTextMuted:     {Light: "#7d4a52", Dark: "#8a90ac"},
	RoleTextFaint:     {Light: "#a07a80", Dark: "#676c83"},
	RoleBrand:         {Light: "#a80848", Dark: "#fcc5e9"},
	RoleOnBrand:       {Light: "#fbeef6", Dark: "#1a1e28"},
	RoleNeeds:         {Light: "#a80848", Dark: "#fcc5e9"},
	RoleNew:           {Light: "#a80848", Dark: "#fcc5e9"},
	RoleMark:          {Light: "#681898", Dark: "#add7ff"},
	RoleDone:          {Light: "#2e8058", Dark: "#5de4c7"},
	RoleProgress:      {Light: "#6068b8", Dark: "#89ddff"},
	RoleWorking:       {Light: "#2e8058", Dark: "#5de4c7"},
	RoleBlocked:       {Light: "#c42a2a", Dark: "#d0679d"},
	RoleSentBack:      {Light: "#a85a14", Dark: "#fffac2"},
	RoleExternal:      {Light: "#681898", Dark: "#add7ff"},
	RoleLink:          {Light: "#6068b8", Dark: "#89ddff"},
	RoleCode:          {Light: "#a80848", Dark: "#add7ff"},
	RoleHeading:       {Light: "#a80848", Dark: "#fcc5e9"},
	RoleAdded:         {Light: "#2e8058", Dark: "#5de4c7"},
	RoleRemoved:       {Light: "#c42a2a", Dark: "#d0679d"},
	RoleModified:      {Light: "#a85a14", Dark: "#fffac2"},
	RoleError:         {Light: "#c42a2a", Dark: "#d0679d"},
	RoleOnError:       {Light: "#fbeef6", Dark: "#1a1e28"},
	RoleCursor:        {Light: "#a80848", Dark: "#ffffff"},
}

// Theme resolves roles to colours for one light or dark mode. With plain set (NO_COLOR) it paints nothing:
// glyphs and bold carry every state.
type Theme struct {
	plain bool
	dark  bool
	c     map[Role]color.Color
}

// NewTheme resolves every role: the theme file's value, else the role it borrows from, else the built-in default.
func NewTheme(file config.Theme, dark, plain bool) *Theme {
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

// Filled is a label on a filled background: the one primary action of a screen.
func (t *Theme) Filled(bg, fg Role) lipgloss.Style {
	if t.plain {
		return lipgloss.NewStyle().Bold(true)
	}
	return lipgloss.NewStyle().Background(t.c[bg]).Foreground(t.c[fg]).Bold(true)
}
