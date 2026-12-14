// Package tui is the new utena terminal UI: the frame (header, one centred column, key bar, ? overlay) that
// pages plug into. The old TUI in cmd/utena stays until the cutover.
package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/config"
)

// Options configure the frame.
type Options struct {
	Theme   config.Theme
	NoColor bool
	// Warning is a theme-file problem, shown under ?.
	Warning string
	// Root is the first page; an empty page when nil.
	Root Page
	// News remembers which What's new was read; Notes replaces the built-in release (tests).
	News  NewsStore
	Notes *Release
}

// Model is the frame. It owns the size, the page stack, the theme and the ? overlay.
type Model struct {
	opts     Options
	theme    *Theme
	termDark bool
	width    int
	height   int
	pages    []Page
	need     int
	overlay  bool
	warning  string
	news     bool
	seen     string
}

// New builds the frame.
func New(opts Options) *Model {
	m := &Model{opts: opts, warning: opts.Warning, seen: opts.News.Seen, pages: []Page{emptyPage{}}}
	if opts.Root != nil {
		m.pages = []Page{opts.Root}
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
	m.theme = NewTheme(m.opts.Theme, dark, m.opts.NoColor)
}

func (m *Model) page() Page { return m.pages[len(m.pages)-1] }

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
	case NeedMsg:
		m.need = msg.N
		return m, nil
	case PushMsg:
		m.pages = append(m.pages, msg.Page)
		m.overlay = false
		return m, nil
	case PopMsg:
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
	s := msg.String()
	if s == "ctrl+c" {
		return tea.Quit, true
	}
	if c, ok := m.page().(Capturer); ok && c.Capturing() && !m.overlay {
		return nil, false
	}
	if m.news {
		switch s {
		case "esc", "W":
			m.news = false
		case "q":
			return tea.Quit, true
		}
		return nil, true
	}
	if m.overlay {
		switch s {
		case "?", "esc":
			m.overlay = false
		case "q":
			return tea.Quit, true
		}
		return nil, true
	}
	switch s {
	case "W":
		if m.hasNews() {
			return m.openNews(), true
		}
	case "?":
		m.overlay = true
		return nil, true
	case "q":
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
	switch {
	case m.news:
		body = m.newsBody(col)
	case m.overlay:
		body = m.helpBody(col)
	default:
		body = m.page().View(Context{Width: col, Height: BodyHeight(h), Theme: m.theme})
	}
	out := []string{
		m.header(col),
		"",
		fitHeight(body, BodyHeight(h)),
		"",
		m.keyBar(col),
	}
	if h < chromeLines+1 {
		out = []string{m.header(col)}
	}
	return center(strings.Join(out, "\n"), col, w)
}
