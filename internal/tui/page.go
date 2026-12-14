package tui

import (
	tea "charm.land/bubbletea/v2"
)

// Key is one key of a page: what to press and what it does, in plain words.
type Key struct {
	Key   string
	Label string
}

// Context is what a page draws with: the size of its column and the theme.
type Context struct {
	Width  int
	Height int
	Theme  *Theme
}

// Page is a view that plugs into the frame. The frame draws the header, the key bar and the ? overlay;
// a page draws only the body of the column and answers the keys it lists.
type Page interface {
	// Title is the location shown in the header.
	Title() string
	// Keys are the three or four keys of the key bar.
	Keys() []Key
	// MoreKeys are the page's other keys, listed under ?.
	MoreKeys() []Key
	// Update gets every message the frame does not take itself.
	Update(msg tea.Msg) (Page, tea.Cmd)
	// View draws the body, at most c.Width cells wide.
	View(c Context) string
}

// Capturer is implemented by a page that is taking text, so q and ? reach it instead of the frame.
type Capturer interface {
	Capturing() bool
}

// Initer is implemented by a page that loads something when the frame starts.
type Initer interface {
	Init() tea.Cmd
}

// NeedMsg sets the "◆ N need you" count in the header.
type NeedMsg struct{ N int }

// PushMsg opens a page above the current one; PopMsg returns to the one below.
type (
	PushMsg struct{ Page Page }
	PopMsg  struct{}
)

// emptyPage is the root page until Today lands.
type emptyPage struct{}

func (emptyPage) Title() string                    { return "utena" }
func (emptyPage) Keys() []Key                      { return nil }
func (emptyPage) MoreKeys() []Key                  { return nil }
func (p emptyPage) Update(tea.Msg) (Page, tea.Cmd) { return p, nil }
func (emptyPage) View(Context) string              { return "" }
