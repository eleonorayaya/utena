// Package common is the contract between the frame and its pages: the Page interface, the Context a page draws
// with, and the messages a page sends to the frame. No drawing and no data access. It imports theme and keymap
// only.
package common

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Context is what a page draws with: the size of its column and the theme.
type Context struct {
	Width  int
	Height int
	Theme  *theme.Theme
}

// Page is a view that plugs into the frame. The frame draws the header, the key bar and the ? overlay;
// a page draws only the body of the column and answers the keys it lists.
type Page interface {
	// Title is the location shown in the header.
	Title() string
	// Keys are the page's keys: ShortHelp is the three or four keys of the key bar, FullHelp every key of the
	// page for the ? overlay.
	Keys() keymap.KeyMap
	// Update gets every message the frame does not take itself.
	Update(msg tea.Msg) (Page, tea.Cmd)
	// View draws the body, at most c.Width cells wide.
	View(c Context) string
}

// Capturer is implemented by a page that is taking text, so q and ? reach it instead of the frame.
type Capturer interface {
	Capturing() bool
}

// PushMsg opens a page above the current one; PopMsg returns to the one below.
type (
	PushMsg struct{ Page Page }
	PopMsg  struct{}
)
