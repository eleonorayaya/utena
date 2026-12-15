package tui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/header"
	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/help"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Options configure the frame.
type Options struct {
	Theme   config.Theme
	NoColor bool
	// Warning is a theme-file problem, shown under ?.
	Warning string
	// Root is the first page; an empty page when nil.
	Root common.Page
	// Work and Agents are the servers of the two stores that call one; with none, a store only applies the
	// messages it is given.
	Work   work.Client
	Agents agents.Client
	// Now is the clock; time.Now when nil. Ctx ends the store's server calls. PollEvery is the time between
	// refreshes.
	Now       func() time.Time
	Ctx       context.Context
	PollEvery time.Duration
}

// Model is the frame. It owns the size, the page stack, the theme and the stack of overlays; it sends each
// part the space left for it as a tea.WindowSizeMsg.
type Model struct {
	opts     Options
	theme    *theme.Theme
	termDark bool
	width    int
	height   int
	pages    []common.Page
	stores   stores
	keys     GlobalKeys
	header   header.Model
	keybar   keybar.Model
	overlays []common.Overlay
	warning  string
}

// New builds the frame.
func New(opts Options) *Model {
	m := &Model{opts: opts, stores: newStores(opts), warning: opts.Warning, keys: DefaultGlobalKeys(), pages: []common.Page{emptyPage{}}}
	if opts.Root != nil {
		m.pages = []common.Page{opts.Root}
	}
	m.retheme()
	return m
}

func (m *Model) retheme() {
	dark := m.termDark
	switch m.opts.Theme.Base {
	case "dark":
		dark = true
	case "light":
		dark = false
	}
	m.theme = theme.New(m.opts.Theme, dark, m.opts.NoColor)
}

func (m *Model) page() common.Page { return m.pages[len(m.pages)-1] }

// Init asks the terminal for its background so auto themes pick light or dark, and starts the store.
func (m *Model) Init() tea.Cmd {
	var cmd tea.Cmd
	m.stores, cmd = m.stores.init()
	return tea.Batch(tea.RequestBackgroundColor, cmd)
}

// ctx is what pages read: the theme, the state and the time.
func (m *Model) ctx() common.Context {
	now := time.Now
	if m.opts.Now != nil {
		now = m.opts.Now
	}
	return m.stores.context(common.Context{Theme: m.theme, Now: now()})
}

// Update handles the frame's messages and keys, and hands the rest to the page.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var storeCmd tea.Cmd
	var owned bool
	if m.stores, storeCmd, owned = m.stores.update(msg); owned {
		return m, tea.Batch(storeCmd, m.result(msg))
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, m.resize()
	case tea.BackgroundColorMsg:
		m.termDark = msg.IsDark()
		m.retheme()
		return m, nil
	case common.PushMsg:
		m.overlays = nil
		page, cmd := msg.Page.Update(m.ctx(), m.bodySize())
		m.pages = append(m.pages, page)
		return m, cmd
	case common.PopMsg:
		if len(m.pages) > 1 {
			m.pages = m.pages[:len(m.pages)-1]
		}
		return m, nil
	case tea.KeyPressMsg:
		if cmd, handled := m.key(msg); handled {
			return m, cmd
		}
	}
	p, cmd := m.page().Update(m.ctx(), msg)
	m.pages[len(m.pages)-1] = p
	return m, cmd
}

// result gives the page a store's result (a work.Applied, a work.Failed) after the store applied it, so the page
// can clamp a cursor or close a compose box. Other messages of a store (an action, a poll) are not the page's.
func (m *Model) result(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(store.Event); !ok {
		return nil
	}
	p, cmd := m.page().Update(m.ctx(), msg)
	m.pages[len(m.pages)-1] = p
	return cmd
}

// bodySize is the space a page or an overlay gets: the column, and the height under the header.
func (m *Model) bodySize() tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: ColumnWidth(m.width), Height: BodyHeight(m.height)}
}

// resize tells every part of the frame how much room it has: the one-line header and key bar, and the pages
// and overlays with the chrome taken off.
func (m *Model) resize() tea.Cmd {
	col := ColumnWidth(m.width)
	line := tea.WindowSizeMsg{Width: col, Height: 1}
	m.header, _ = m.header.Update(line)
	m.keybar, _ = m.keybar.Update(line)
	body := m.bodySize()
	var cmds []tea.Cmd
	for i, p := range m.pages {
		var cmd tea.Cmd
		m.pages[i], cmd = p.Update(m.ctx(), body)
		cmds = append(cmds, cmd)
	}
	for i, o := range m.overlays {
		m.overlays[i], _ = o.Update(body)
	}
	return tea.Batch(cmds...)
}

func (m *Model) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if key.Matches(msg, m.keys.ForceQuit) {
		return tea.Quit, true
	}
	if top := len(m.overlays) - 1; top >= 0 {
		var act common.Action
		m.overlays[top], act = m.overlays[top].Update(msg)
		return m.apply(act), true
	}
	if c, ok := m.page().(common.Capturer); ok && c.Capturing() {
		return nil, false
	}
	switch {
	case key.Matches(msg, m.keys.Help):
		m.openHelp()
		return nil, true
	case key.Matches(msg, m.keys.Quit):
		return tea.Quit, true
	}
	return nil, false
}

// apply does what the top overlay asked: close it, and send its message on.
func (m *Model) apply(act common.Action) tea.Cmd {
	if act.Close && len(m.overlays) > 0 {
		m.overlays = m.overlays[:len(m.overlays)-1]
	}
	if act.Msg == nil {
		return nil
	}
	msg := act.Msg
	return func() tea.Msg { return msg }
}

// openHelp puts the ? overlay on the stack: the page's keys, then the frame's.
func (m *Model) openHelp() {
	o, _ := help.New([]help.Section{
		{Title: "Keys", Groups: m.page().Keys().FullHelp()},
		{Title: "Everywhere", Groups: m.keys.FullHelp()},
	}, m.warning, m.keys.HelpClose, m.keys.Quit).Update(m.bodySize())
	m.overlays = append(m.overlays, o)
}

// View draws header, body and key bar in the centred column.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m *Model) render() string {
	w, h := m.width, m.height
	if w == 0 || h == 0 {
		return ""
	}
	col := ColumnWidth(w)
	m.header.Title, m.header.Need = m.page().Title(), work.NeedYou(m.stores.work.State())
	var body string
	keys := append(append([]key.Binding{}, m.page().Keys().ShortHelp()...), m.keys.ShortHelp()...)
	if top := len(m.overlays) - 1; top >= 0 {
		body = m.overlays[top].View(m.theme)
		keys = m.overlays[top].Keys().ShortHelp()
	} else {
		body = m.page().View(m.ctx())
	}
	m.keybar.Keys = keys
	out := []string{
		m.header.View(m.theme),
		"",
		fitHeight(body, BodyHeight(h)),
		"",
		m.keybar.View(m.theme),
	}
	if h < chromeLines+1 {
		out = []string{m.header.View(m.theme)}
	}
	return center(strings.Join(out, "\n"), col, w)
}
