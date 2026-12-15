// Package tui is utena's terminal UI: a frame (header, one centred column, key bar, overlays) that pages plug into.
//
// # Packages
//
//	tui              the frame: sizes every part, holds the page stack, the overlays and the stores (stores.go)
//	common           Page, Context, Capturer, Overlay, Action, PushMsg, PopMsg: the contract between frame and pages
//	store/<type>     one store per data type: store/work (work items), store/toasts; store holds what they share
//	components/<n>   a piece of screen used in more than one place (header, keybar)
//	dialogs/<n>      an overlay (help)
//	theme            colour roles; the only colour literals
//	keymap           keys as key.Binding values; no key string is compared inline
//	layout, format   width arithmetic, text helpers
//	tuitest          test helpers, the fake clients of the stores
//
// theme, keymap, layout and format import nothing else from internal/tui. A store imports api and store only;
// stores do not import each other.
//
// # Data
//
// One store per data type (work items now; agents, comments, toasts and others as their pages arrive). Each store
// holds that type's data together with everything about loading it: loading/loaded/failed, last refreshed, last
// error, in-flight actions on its items, and its own server calls. There are no stores about other stores (no
// status store). Toasts are a data type of their own, so a toasts store, which components dispatch toasts to, is
// fine; what is ruled out is a store that tracks other stores.
//
// A store's API is methods that return the new store and a tea.Cmd: Approve(id, text) marks the item in flight
// and returns the command that calls the server. Each call answers with one message of its own (work.Listed,
// work.Shown, work.Approved), which the store's Update applies in a plain switch. Commands never change a store;
// one refresh is one call; nothing on screen is ahead of the server (no optimistic updates, no undo). The stores
// live in the frame's common.Context; the frame offers every message to every store, then gives it to the page.
//
// # A page
//
//	type Page struct{ keys keys; sel string }  // UI state only: a cursor as an item ID, text being typed
//
//	func (p *Page) Update(c *common.Context, msg tea.Msg) (common.Page, tea.Cmd) {
//		switch msg := msg.(type) {
//		case tea.KeyPressMsg:
//			if key.Matches(msg, p.keys.Approve) {
//				var cmd tea.Cmd
//				c.Work, cmd = c.Work.Approve(p.sel, "")
//				return p, cmd
//			}
//		case work.Approved: // after the store applied it
//			return p, func() tea.Msg { return toasts.Toast{Text: "Approved " + msg.ID, Err: msg.Err} }
//		}
//		return p, nil
//	}
//
// View(c) reads c.Work.State() through selectors (work.NeedYou). Its size arrives as a tea.WindowSizeMsg, chrome
// already taken off. Keys is a keymap.PageKeys: Short feeds the key bar, Full the ? overlay. A page that takes
// text implements common.Capturer.
//
// # A component
//
//	type Model struct{ Title string; width int }
//	func (m Model) Update(msg tea.Msg) (Model, tea.Cmd)  // takes its width from tea.WindowSizeMsg
//	func (m Model) View(t *theme.Theme) string           // never wider than that width
//
// # Tests
//
// teatest drives each part through its model: tuitest.Start or tuitest.Run for the frame, tuitest.Host for a
// component or a store, with the store's fake client (tuitest.FakeWork). Check single facts with plain
// assertions on the screen text; a golden (tuitest.Golden, one per case at 80 columns, plus GoldenAt 46 only
// where the layout changes) for what is more than a sentence. The theme is tested once, in theme.
package tui
