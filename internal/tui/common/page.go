// Package common is the contract between the frame and its pages: the Page interface, and the messages a page sends to the frame. No drawing and no data access. It imports theme and keymap,
// no store.
package common

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page is a view that plugs into the frame. A page gets what it reads (the theme, a store) at construction; its
// size arrives as a tea.WindowSizeMsg in Update, with the frame's chrome taken off. The frame draws the header, the key bar and the ? overlay;
// a page draws only the body of the column and answers the keys it lists.
type Page interface {
	// Title is the location shown in the header.
	Title() string
	// Keys are the page's keys: ShortHelp is the three or four keys of the key bar, FullHelp every key of the
	// page for the ? overlay.
	Keys() keymap.KeyMap
	// Init is the command a page runs when the frame opens it, for what it needs to ask for (a request message);
	// nil when it needs nothing.
	Init() tea.Cmd
	// Focused reports whether a form or input in the page has focus and takes every key, so the frame leaves q and ?
	// to it.
	Focused() bool
	// Update gets every message the frame does not take itself, and the size of the body as a tea.WindowSizeMsg.
	Update(msg tea.Msg) (Page, tea.Cmd)
	// View draws the body, at most as wide as the last size it was given.
	View() string
}

// Overlay is a dialog on top of the page: it takes the keys while it is open, draws in place of the body and
// returns a command instead of changing anything itself: closing is the CloseOverlayMsg it sends, any other result
// is a message. The frame keeps a stack of them.
type Overlay interface {
	// Keys are the keys of the key bar while this overlay is on top.
	Keys() keymap.KeyMap
	// Update gets the keys and the size (a tea.WindowSizeMsg with the frame's chrome subtracted).
	Update(msg tea.Msg) (Overlay, tea.Cmd)
	// View draws the body, at most as wide as the last size it was given.
	View(t *theme.Theme) string
}

// CloseOverlayMsg asks the frame to close the overlay on top. CloseOverlay is the command that sends it.
type CloseOverlayMsg struct{}

// CloseOverlay is a tea.Cmd that closes the overlay on top.
func CloseOverlay() tea.Msg { return CloseOverlayMsg{} }

// ShowMsg asks the frame to put an overlay on top of the page.
type ShowMsg struct{ Overlay Overlay }

// OpenMsg asks the frame to open the page of a route (by name) for the item with this ID. A route the frame does
// not know opens nothing.
type OpenMsg struct{ Route, ID string }

// BackMsg is what a page sends to go back to the page below and tell it which item the person leaves, by ID. The
// frame pops the page and gives the message to the page revealed; a page that has no use for it ignores it.
type BackMsg struct{ ID string }

type ShowPanelMsg struct{ Page Page }

type ClosePanelMsg struct{}

// FullscreenMsg tells the panel page whether the panel is fullscreen. The frame sends it when the panel opens and
// whenever fullscreen changes.
type FullscreenMsg struct{ On bool }

// PushMsg opens a page above the current one; PopMsg returns to the one below.
type (
	PushMsg struct{ Page Page }
	PopMsg  struct{}
)

// Parenter is a page, or a panel, that shows something with a parent: ParentID is the ID of the goal that holds
// the item shown, or empty when there is none. The frame opens it on g p.
type Parenter interface{ ParentID() string }

// OpenGoal is the command that opens the page of the goal with this ID.
func OpenGoal(id string) tea.Cmd {
	return func() tea.Msg { return OpenMsg{Route: "goal", ID: id} }
}
