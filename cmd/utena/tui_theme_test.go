package main

import (
	"image/color"
	"testing"

	"github.com/eleonorayaya/utena/internal/config"
)

func rgb(c color.Color) [3]uint32 {
	r, g, b, _ := c.RGBA()
	return [3]uint32{r >> 8, g >> 8, b >> 8}
}

func TestNewPalette_PicksTheHalfForTheBackground(t *testing.T) {
	t.Parallel()

	dark := newPalette(config.Theme{}, true, false)
	light := newPalette(config.Theme{}, false, false)
	equal(t, [3]uint32{0x7a, 0xa2, 0xf7}, rgb(dark.accent))
	equal(t, [3]uint32{0x3d, 0x59, 0xa1}, rgb(light.accent))
	equal(t, [3]uint32{0xe0, 0xaf, 0x68}, rgb(dark.wait))
	equal(t, [3]uint32{0x8f, 0x5e, 0x15}, rgb(light.wait))
}

func TestNewPalette_AGivenTokenReplacesTheDefaultAndAMissingHalfKeepsIt(t *testing.T) {
	t.Parallel()

	theme := config.Theme{Tokens: map[string]config.ThemeColor{
		"accent": {Light: "#010203", Dark: "#040506"},
		"wait":   {Dark: "#ffc857"},
	}}
	dark := newPalette(theme, true, false)
	light := newPalette(theme, false, false)
	equal(t, [3]uint32{4, 5, 6}, rgb(dark.accent))
	equal(t, [3]uint32{1, 2, 3}, rgb(light.accent))
	equal(t, [3]uint32{0xff, 0xc8, 0x57}, rgb(dark.wait))
	equal(t, [3]uint32{0x8f, 0x5e, 0x15}, rgb(light.wait))
	equal(t, [3]uint32{0xf7, 0x76, 0x8e}, rgb(dark.blocked))
}

func TestNewPalette_TextIsTheTerminalsOwnUnlessGiven(t *testing.T) {
	t.Parallel()

	if newPalette(config.Theme{}, true, false).text != nil {
		t.Error("text must be unset by default")
	}
	given := newPalette(config.Theme{Tokens: map[string]config.ThemeColor{"text": {Light: "#111111", Dark: "#eeeeee"}}}, true, false)
	equal(t, [3]uint32{0xee, 0xee, 0xee}, rgb(given.text))
}

func TestNewPalette_BorderDefaultsToTheAltAccent(t *testing.T) {
	t.Parallel()

	def := newPalette(config.Theme{}, true, false)
	equal(t, rgb(def.accentAlt), rgb(def.border))
	set := newPalette(config.Theme{Tokens: map[string]config.ThemeColor{"border": {Dark: "#abcdef"}}}, true, false)
	equal(t, [3]uint32{0xab, 0xcd, 0xef}, rgb(set.border))
	missingHalf := newPalette(config.Theme{Tokens: map[string]config.ThemeColor{"border": {Dark: "#abcdef"}}}, false, false)
	equal(t, rgb(missingHalf.accentAlt), rgb(missingHalf.border))
}

func TestNewPalette_PillBackgroundsAreDerivedUnlessGiven(t *testing.T) {
	t.Parallel()

	derived := newPalette(config.Theme{}, true, false)
	given := newPalette(config.Theme{Tokens: map[string]config.ThemeColor{"pill_wait": {Dark: "#3a2f12"}}}, true, false)
	equal(t, [3]uint32{0x3a, 0x2f, 0x12}, rgb(given.pills[pillWait].bg))
	if rgb(derived.pills[pillWait].bg) == rgb(given.pills[pillWait].bg) {
		t.Error("the derived background equals the given one")
	}
	equal(t, rgb(derived.wait), rgb(derived.pills[pillWait].fg))
	if rgb(derived.pills[pillWait].bg) == rgb(derived.wait) {
		t.Error("the dark pill background must be a darkened wait colour")
	}

	light := newPalette(config.Theme{}, false, false)
	if rgb(light.pills[pillWait].bg) == rgb(light.wait) || rgb(light.pills[pillWait].fg) == rgb(light.wait) {
		t.Error("the light pill must lighten the background and darken the text")
	}
}

func TestPalette_PlainStylesAddNothing(t *testing.T) {
	t.Parallel()

	p := newPalette(config.Theme{}, true, true)
	for name, got := range map[string]string{
		"fg":   p.fg(p.accent).Render("x"),
		"bold": p.bold().Render("x"),
		"bfg":  p.boldFg(p.accent).Render("x"),
		"onb":  p.onBar(p.accent, true).Render("x"),
	} {
		equal(t, "x", got, name)
	}
	equal(t, " word ", p.pill("word", pillWait))
	equal(t, " utena ", p.appPill("utena"))
}
