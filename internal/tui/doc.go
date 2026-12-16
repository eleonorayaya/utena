// Package tui is utena's terminal UI: a frame (header, one centred column, key bar, overlays) that pages plug into.
//
// # Packages
//
//	tui              the frame: sizes every part, holds the page stack, the overlays and the stores
//	store/work       the work items store; the header count is work.NeedYou
//	store/toasts     what to tell the person; a component or page dispatches a toasts.Toast as a command
//	common           Page, Context, Capturer, Overlay, Action, OpenMsg, PushMsg, PopMsg: the contract between frame and pages
//	pages/<n>        a page (worklist, the one the TUI starts on; goalpage, opened from it; taskpage, from the goal)
//	components/<n>   a piece of screen used in more than one place (header, toast, keybar)
//	dialogs/<n>      an overlay (help, the ? keys)
//	theme            colour roles; the only colour literals
//	keymap           keys as key.Binding values; no key string is compared inline
//	layout, format   width arithmetic, text helpers
//	tuitest          test helpers and the stores' fake clients (FakeWork)
//
// theme, keymap, layout and format import nothing else from internal/tui; common imports theme, keymap and the work
// store only; a store imports api only.
//
// # Data
//
// One store per data type (work items now; agents, comments, toasts and others as their pages arrive). Each store
// holds that type's data together with everything about loading it: loading/loaded/failed, last refreshed, last
// error, in-flight actions on its items, and its own server calls. There are no stores about other stores (no
// status store). Toasts are a data type of their own, so a toasts store, which components dispatch toasts to, is
// fine; what is ruled out is a store that tracks other stores.
//
// A store is a value the frame holds. Its methods return the new store and the tea.Cmd that calls the server
// (Refresh); each call answers with one message (work.Listed), which the store's Update applies in a plain switch.
// The frame gives each store its own messages (work.Identified, Listed, Polled, Approved; common.ApproveMsg, which a page sends to approve a task; toasts.Toast, and every
// key press, which clears the toasts); a failed approve it hands to the toasts store as a toasts.Toast. One refresh
// is one call; no optimistic updates.
//
// # A page
//
//	type Page struct{ keys keys; sel string } // UI state only: a cursor as an item ID, text being typed
//
//	func (p *Page) Title() string       { return "Today" }
//	func (p *Page) Keys() keymap.KeyMap { return keymap.PageKeys{Short: ..., Full: ...} } // key bar, ? overlay
//	func (p *Page) Update(msg tea.Msg, c common.Context) (common.Page, tea.Cmd) { // c.Work: the stores, read only
//		switch msg := msg.(type) {
//		case tea.WindowSizeMsg: // the body's size, the frame's chrome already taken off
//		case tea.KeyPressMsg:
//			if key.Matches(msg, p.keys.Next) { ... }
//		}
//		return p, nil
//	}
//	func (p *Page) View(c common.Context) string // colours from c.Theme only
//
// A page opens another by returning a common.OpenMsg{Route, ID}; the frame looks the route up in Options.Routes and
// opens nothing for a route it has not got.
//
// A page that takes text implements common.Capturer, so q and ? reach it.
//
// # A component
//
//	type Model struct{ width int }
//	func (m Model) Update(msg tea.Msg) (Model, tea.Cmd)                 // its width arrives as a tea.WindowSizeMsg
//	func (m Model) View(t *theme.Theme, title string, w work.Store) string // never wider than that width
//
// A component works out what it shows from what it is given (the header counts work.NeedYou itself); the frame
// passes stores, messages and sizes down and lays out the parts, and sets no component field.
//
// An overlay is the same, implementing common.Overlay: it returns a common.Action (close, or a message to send
// on) instead of changing anything itself.
//
// # Tests
//
// teatest drives each part through its model: tuitest.Run for the frame, tuitest.Host for a component or an
// overlay. Check single facts with plain assertions on the text (tuitest.PlainTheme). Take a golden only for what
// is more than a sentence: tuitest.Golden, one per case at 80 columns in tuitest.Theme, plus tuitest.GoldenAt 46
// where the layout changes at phone width. The theme is tested once, in theme.
package tui
