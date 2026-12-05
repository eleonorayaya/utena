package main

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/config"
)

var tuiDefaultTheme = map[string]config.ThemeColor{
	"accent":     {Light: "#3d59a1", Dark: "#7aa2f7"},
	"accent_alt": {Light: "#6b50ff", Dark: "#9d7cd8"},
	"muted":      {Light: "#6b7089", Dark: "#8a91ad"},
	"faint":      {Light: "#c9ccda", Dark: "#3b4056"},
	"selection":  {Light: "#dde3f5", Dark: "#24283b"},
	"bar":        {Light: "#d5d9ea", Dark: "#1f2335"},
	"on_accent":  {Light: "#ffffff", Dark: "#1b1325"},
	"wait":       {Light: "#8f5e15", Dark: "#e0af68"},
	"blocked":    {Light: "#c4304f", Dark: "#f7768e"},
	"working":    {Light: "#216e9a", Dark: "#7dcfff"},
	"ok":         {Light: "#4c7a1e", Dark: "#9ece6a"},
	"done":       {Light: "#8990b3", Dark: "#565f89"},
	"error":      {Light: "#c4304f", Dark: "#f7768e"},
}

type pillKind int

const (
	pillWait pillKind = iota
	pillBlocked
	pillWorking
	pillOK
	pillAccent
)

type pill struct {
	fg color.Color
	bg color.Color
}

type palette struct {
	plain     bool
	dark      bool
	accent    color.Color
	accentAlt color.Color
	text      color.Color
	muted     color.Color
	faint     color.Color
	border    color.Color
	selection color.Color
	bar       color.Color
	onAccent  color.Color
	wait      color.Color
	blocked   color.Color
	working   color.Color
	ok        color.Color
	done      color.Color
	err       color.Color
	pills     map[pillKind]pill
}

func newPalette(theme config.Theme, dark, plain bool) palette {
	pick := func(name string) color.Color {
		c, ok := theme.Tokens[name]
		if !ok {
			c = config.ThemeColor{}
		}
		def := tuiDefaultTheme[name]
		hex := def.Light
		given := c.Light
		if dark {
			hex, given = def.Dark, c.Dark
		}
		if given != "" {
			hex = given
		}
		if hex == "" {
			return nil
		}
		return lipgloss.Color(hex)
	}
	p := palette{plain: plain, dark: dark}
	p.accent = pick("accent")
	p.accentAlt = pick("accent_alt")
	p.text = pick("text")
	p.muted = pick("muted")
	p.faint = pick("faint")
	p.selection = pick("selection")
	p.bar = pick("bar")
	p.onAccent = pick("on_accent")
	p.wait = pick("wait")
	p.blocked = pick("blocked")
	p.working = pick("working")
	p.ok = pick("ok")
	p.done = pick("done")
	p.err = pick("error")
	p.border = p.accentAlt
	if _, ok := theme.Tokens["border"]; ok {
		p.border = pickGiven(theme, "border", dark, p.accentAlt)
	}
	p.pills = map[pillKind]pill{
		pillWait:    derivePill(p.wait, pickGiven(theme, "pill_wait", dark, nil), dark),
		pillBlocked: derivePill(p.blocked, pickGiven(theme, "pill_blocked", dark, nil), dark),
		pillWorking: derivePill(p.working, pickGiven(theme, "pill_working", dark, nil), dark),
		pillOK:      derivePill(p.ok, pickGiven(theme, "pill_ok", dark, nil), dark),
		pillAccent:  derivePill(p.accent, pickGiven(theme, "pill_accent", dark, nil), dark),
	}
	return p
}

func pickGiven(theme config.Theme, name string, dark bool, fallback color.Color) color.Color {
	c, ok := theme.Tokens[name]
	if !ok {
		return fallback
	}
	hex := c.Light
	if dark {
		hex = c.Dark
	}
	if hex == "" {
		return fallback
	}
	return lipgloss.Color(hex)
}

func derivePill(base, given color.Color, dark bool) pill {
	if dark {
		out := pill{fg: base, bg: lipgloss.Darken(base, 0.72)}
		if given != nil {
			out.bg = given
		}
		return out
	}
	out := pill{fg: lipgloss.Darken(base, 0.25), bg: lipgloss.Lighten(base, 0.82)}
	if given != nil {
		out.bg = given
	}
	return out
}

func (p palette) fg(c color.Color) lipgloss.Style {
	if p.plain || c == nil {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(c)
}

func (p palette) bold() lipgloss.Style {
	if p.plain {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Bold(true)
}

func (p palette) boldFg(c color.Color) lipgloss.Style {
	if p.plain {
		return lipgloss.NewStyle()
	}
	s := lipgloss.NewStyle().Bold(true)
	if c != nil {
		s = s.Foreground(c)
	}
	return s
}

func (p palette) pill(text string, kind pillKind) string {
	if p.plain {
		return lipgloss.NewStyle().Padding(0, 1).Render(text)
	}
	pl := p.pills[kind]
	return lipgloss.NewStyle().Foreground(pl.fg).Background(pl.bg).Padding(0, 1).Render(text)
}

func (p palette) appPill(text string) string {
	if p.plain {
		return lipgloss.NewStyle().Padding(0, 1).Render(text)
	}
	return lipgloss.NewStyle().Background(p.accent).Foreground(p.onAccent).Bold(true).Padding(0, 1).Render(text)
}

func (p palette) onBar(fg color.Color, bold bool) lipgloss.Style {
	if p.plain {
		return lipgloss.NewStyle()
	}
	s := lipgloss.NewStyle().Background(p.bar).Foreground(fg)
	if bold {
		s = s.Bold(true)
	}
	return s
}
