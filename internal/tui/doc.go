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
//	common   Page, Context, Capturer, PushMsg, PopMsg: the contract between the frame and its pages
//
// theme, keymap, layout and format import nothing else from internal/tui; common imports theme and keymap
// only. A test (imports_test.go) holds the compiler to this.
//
// # Components
//
// Each repeated piece of screen is a small value with a View method (or a render function) in its own file:
// Header (header.go), KeyBar (keybar.go) and HelpOverlay (helpoverlay.go). They take the theme and a width and
// return text no wider than the width. A new piece of screen that appears in two places becomes a component
// of the same shape, with its own test, instead of a snippet inside a page.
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
// A page implements common.Page: Title for the header, Keys, Update and View. A page that takes text
// implements common.Capturer so q and ? reach it.
package tui
