// Package common is the contract between the frame and its pages: the Page interface, the Context a page draws
// with, and the messages a page sends to the frame. No drawing and no server calls. It imports theme, keymap
// and the stores.
package common

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/notices"
	"github.com/eleonorayaya/utena/internal/tui/store/status"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Context is what a page reads: the theme, the time and the state of each store. Its size is not here: it arrives
// as a tea.WindowSizeMsg in Update, with the frame's chrome taken off. It holds values, so a page cannot reach a
// store, only read what it holds.
type Context struct {
	Theme   *theme.Theme
	Now     time.Time
	Work    work.State
	Agents  agents.State
	Status  status.State
	Notices notices.State
}

// Page is a view that plugs into the frame. The frame draws the header, the key bar and the ? overlay;
// a page draws only the body of the column and answers the keys it lists.
type Page interface {
	// Title is the location shown in the header.
	Title() string
	// Keys are the page's keys: ShortHelp is the three or four keys of the key bar, FullHelp every key of the
	// page for the ? overlay.
	Keys() keymap.KeyMap
	// Update gets every message the frame does not take itself, the size of the body as a tea.WindowSizeMsg and,
	// after a store applied a result, that result (a work.Applied, a work.Failed). The states in c are current.
	Update(c Context, msg tea.Msg) (Page, tea.Cmd)
	// View draws the body, at most as wide as the last size it was given.
	View(c Context) string
}

// Capturer is implemented by a page that is taking text, so q and ? reach it instead of the frame.
type Capturer interface {
	Capturing() bool
}

// Overlay is a dialog on top of the page: it takes the keys while it is open, draws in place of the body and
// returns an Action instead of changing anything itself. The frame keeps a stack of them.
type Overlay interface {
	// Keys are the keys of the key bar while this overlay is on top.
	Keys() keymap.KeyMap
	// Update gets the keys and the size (a tea.WindowSizeMsg with the frame's chrome subtracted).
	Update(msg tea.Msg) (Overlay, Action)
	// View draws the body, at most as wide as the last size it was given.
	View(t *theme.Theme) string
}

// Action is what an overlay asks of the frame: Close it, and/or run Msg (the frame sends it on).
type Action struct {
	Close bool
	Msg   tea.Msg
}

// PushMsg opens a page above the current one; PopMsg returns to the one below.
type (
	PushMsg struct{ Page Page }
	PopMsg  struct{}
)
