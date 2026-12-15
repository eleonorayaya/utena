// Package tui is the new utena terminal UI: a frame (header, one centred reading column, key bar and a ?
// overlay) that pages plug into.
//
// # Layout
//
// The frame (header, key bar, ? overlay, routing of messages) is this package. What it and the pages share
// lives in leaf packages, each one noun:
//
//	theme    colour roles, the built-in defaults, Theme (Fg, Bold, Filled); the only colour literals
//	keymap   Bind, KeyMap, PageKeys: keys as key.Binding values
//	layout   Fit, Spread, PadRight, Narrow: width arithmetic
//	format   Age, SinceText: text helpers
//	common   Page, Context, Capturer, Overlay, Action, PushMsg, PopMsg: the contract between the frame and its pages
//	data     the store: State, actions, reducer, selectors, the server Client and the poll
//
// theme, keymap, layout and format import nothing else from internal/tui; common imports theme, keymap and data; data imports api only.
//
// # Components, dialogs and the frame
//
// A repeated piece of screen is a component in components/<name>: a bubbles-style Model with New, Update and
// View. Its size arrives as a tea.WindowSizeMsg in Update, with the parent's chrome already subtracted, and its
// View draws no wider than that. components/header and components/keybar are the frame's. A new piece that
// appears in two places becomes a component of the same shape, with its own teatest file and goldens in its
// own testdata directory.
//
// An overlay is a dialog in dialogs/<name> that implements common.Overlay: it takes the keys while it is on
// top of the frame's stack, draws in place of the body, and returns a common.Action (close, or a message to
// send on) instead of changing anything itself. dialogs/help is the ? overlay.
//
// The frame (this package) sends every part its size, opens help on the stack, owns the data.Store and reads the
// header count from it (data.NeedYou). tuitest holds the helpers tests share: Run, Key, the Host that runs a component as a program, and
// Matrix, the golden files for light and dark at four widths.
//
// # Data
//
// State is read-only: pages read it through Context.State and selectors, keep only UI state of their own (a cursor
// as an item ID, text being typed), and change anything by returning data.Send(action). The Store applies actions
// and server answers in one Update; a server call is a command that returns a message and never changes the
// Store. An action shows as in flight (State.InFlight) until the server answers, then the list is read again, so
// nothing on screen is ahead of the server. After the store applies an answer the frame gives the page a
// data.ChangedMsg.
//
// # Keys
//
// Keys are key.Binding values (charm.land/bubbles/v2/key); no key string is compared inline. The frame's own
// keys are GlobalKeys (keys.go). A page declares its keys once, as a struct of bindings with a Keys method that
// returns a keymap.KeyMap (keymap.PageKeys is the plain implementation):
//
//	type todayKeys struct{ Next, Open, Approve key.Binding }
//
//	func newTodayKeys() todayKeys {
//		return todayKeys{
//			Next:    keymap.Bind("n", "next", "n"),
//			Open:    keymap.Bind("enter", "open", "enter"),
//			Approve: keymap.Bind("a", "approve", "a"),
//		}
//	}
//
//	func (p *Today) Keys() keymap.KeyMap {
//		k := p.keys
//		return keymap.PageKeys{
//			Short: []key.Binding{k.Next, k.Open},
//			Full:  [][]key.Binding{{k.Next, k.Open, k.Approve}},
//		}
//	}
//
// Update matches with key.Matches(msg, k.Next). Short feeds the key bar (three or four keys); Full feeds the ?
// overlay and lists every key of the page, the short ones too. Disable a binding with SetEnabled(false) and it
// leaves both.
//
// # Pages
//
// A page implements common.Page: Title for the header, Keys, Update (which also receives its size as a
// tea.WindowSizeMsg) and View. A page that takes text
// implements common.Capturer so q and ? reach it.
package tui
