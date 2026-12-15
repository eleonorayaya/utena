package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/common"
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
}

// Model is the frame. It owns the size, the page stack, the theme and the ? overlay.
type Model struct {
	opts     Options
	theme    *theme.Theme
	termDark bool
	width    int
	height   int
	pages    []common.Page
	// Need is the count in the header, "◆ N need you". It is a plain field until the store supplies it.
	Need    int
	keys    GlobalKeys
	overlay bool
	warning string
}

// New builds the frame.
func New(opts Options) *Model {
	m := &Model{opts: opts, warning: opts.Warning, keys: DefaultGlobalKeys(), pages: []common.Page{emptyPage{}}}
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

// Init asks the terminal for its background so auto themes pick light or dark.
func (m *Model) Init() tea.Cmd { return tea.RequestBackgroundColor }

// Update handles the frame's messages and keys, and hands the rest to the page.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.BackgroundColorMsg:
		m.termDark = msg.IsDark()
		m.retheme()
		return m, nil
	case common.PushMsg:
		m.pages = append(m.pages, msg.Page)
		m.overlay = false
		return m, nil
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
	p, cmd := m.page().Update(msg)
	m.pages[len(m.pages)-1] = p
	return m, cmd
}

func (m *Model) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if key.Matches(msg, m.keys.ForceQuit) {
		return tea.Quit, true
	}
	if c, ok := m.page().(common.Capturer); ok && c.Capturing() && !m.overlay {
		return nil, false
	}
	if m.overlay {
		switch {
		case key.Matches(msg, m.keys.HelpClose):
			m.overlay = false
		case key.Matches(msg, m.keys.Quit):
			return tea.Quit, true
		}
		return nil, true
	}
	switch {
	case key.Matches(msg, m.keys.Help):
		m.overlay = true
		return nil, true
	case key.Matches(msg, m.keys.Quit):
		return tea.Quit, true
	}
	return nil, false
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
	var body string
	if m.overlay {
		body = m.helpOverlay().View(m.theme, col)
	} else {
		body = m.page().View(common.Context{Width: col, Height: BodyHeight(h), Theme: m.theme})
	}
	out := []string{
		m.headerView(col),
		"",
		fitHeight(body, BodyHeight(h)),
		"",
		m.keyBarView(col),
	}
	if h < chromeLines+1 {
		out = []string{m.headerView(col)}
	}
	return center(strings.Join(out, "\n"), col, w)
}

func (m *Model) headerView(col int) string {
	return Header{Title: m.page().Title(), Need: m.Need}.View(m.theme, col)
}

func (m *Model) keyBarView(col int) string {
	keys := append(append([]key.Binding{}, m.page().Keys().ShortHelp()...), m.keys.ShortHelp()...)
	if m.overlay {
		keys = m.keys.overlayKeys()
	}
	return KeyBar{Keys: keys}.View(m.theme, col)
}

func (m *Model) helpOverlay() HelpOverlay {
	return HelpOverlay{
		Sections: []HelpSection{
			{Title: "Keys", Groups: m.page().Keys().FullHelp()},
			{Title: "Everywhere", Groups: m.keys.FullHelp()},
		},
		Warning: m.warning,
	}
}
