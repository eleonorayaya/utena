package main

import "charm.land/bubbles/v2/key"

type tuiKeys struct {
	up      key.Binding
	down    key.Binding
	open    key.Binding
	back    key.Binding
	refresh key.Binding
	help    key.Binding
	quit    key.Binding
	redraw  key.Binding
	pageUp  key.Binding
	pageDn  key.Binding
	top     key.Binding
	bottom  key.Binding
}

func newTuiKeys() tuiKeys {
	return tuiKeys{
		up:      key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑ k", "up")),
		down:    key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓ j", "down")),
		open:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("⏎", "open")),
		back:    key.NewBinding(key.WithKeys("esc", "backspace"), key.WithHelp("esc", "back")),
		refresh: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		quit:    key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		redraw:  key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("ctrl+l", "redraw")),
		pageUp:  key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "scroll up")),
		pageDn:  key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "scroll down")),
		top:     key.NewBinding(key.WithKeys("home"), key.WithHelp("home", "top")),
		bottom:  key.NewBinding(key.WithKeys("end"), key.WithHelp("end", "bottom")),
	}
}

func (k tuiKeys) nowHelp() [][]key.Binding {
	return [][]key.Binding{{k.up, k.down, k.open}, {k.refresh, k.redraw, k.help, k.quit}}
}

func (k tuiKeys) itemHelp() [][]key.Binding {
	return [][]key.Binding{{k.up, k.down, k.pageUp, k.pageDn, k.top, k.bottom}, {k.back, k.refresh, k.redraw, k.help, k.quit}}
}
