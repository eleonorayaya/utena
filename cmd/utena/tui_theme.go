package main

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/eleonorayaya/utena/internal/config"
)

var tuiDefaultTheme = map[string]config.ThemeColor{
	"accent":    {Light: "#3d59a1", Dark: "#7aa2f7"},
	"muted":     {Light: "#6b7089", Dark: "#8a91ad"},
	"selection": {Light: "#dde3f5", Dark: "#24283b"},
	"wait":      {Light: "#8f5e15", Dark: "#e0af68"},
	"blocked":   {Light: "#c4304f", Dark: "#f7768e"},
	"error":     {Light: "#c4304f", Dark: "#f7768e"},
}

type palette struct {
	plain     bool
	accent    color.Color
	text      color.Color
	muted     color.Color
	selection color.Color
	wait      color.Color
	blocked   color.Color
	err       color.Color
}

func newPalette(theme config.Theme, dark, plain bool) palette {
	pick := func(name string) color.Color {
		def := tuiDefaultTheme[name]
		hex := def.Light
		if dark {
			hex = def.Dark
		}
		if given, ok := theme.Tokens[name]; ok {
			half := given.Light
			if dark {
				half = given.Dark
			}
			if half != "" {
				hex = half
			}
		}
		if hex == "" {
			return nil
		}
		return lipgloss.Color(hex)
	}
	return palette{
		plain:     plain,
		accent:    pick("accent"),
		text:      pick("text"),
		muted:     pick("muted"),
		selection: pick("selection"),
		wait:      pick("wait"),
		blocked:   pick("blocked"),
		err:       pick("error"),
	}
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

func (p palette) dim(s string) string { return p.fg(p.muted).Render(s) }
