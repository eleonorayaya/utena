package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/pane"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

type PanelKeys struct{ Focus, Close, Fullscreen key.Binding }

func DefaultPanelKeys() PanelKeys {
	return PanelKeys{
		Focus:      keymap.Bind("tab", "switch side", "tab"),
		Close:      keymap.Bind("esc", "close", "esc"),
		Fullscreen: keymap.Bind("f", "fullscreen", "f"),
	}
}

type panelKeyMap struct {
	inner keymap.KeyMap
	frame []key.Binding
}

func (k panelKeyMap) ShortHelp() []key.Binding {
	return append(withoutEsc(k.inner.ShortHelp()), k.frame...)
}

func (k panelKeyMap) FullHelp() [][]key.Binding {
	var groups [][]key.Binding
	for _, g := range k.inner.FullHelp() {
		groups = append(groups, withoutEsc(g))
	}
	return append(groups, k.frame)
}

func withoutEsc(bs []key.Binding) []key.Binding {
	var out []key.Binding
	for _, b := range bs {
		keys := slices.DeleteFunc(slices.Clone(b.Keys()), func(k string) bool { return k == "esc" })
		if len(keys) == len(b.Keys()) {
			out = append(out, b)
			continue
		}
		if len(keys) == 0 {
			continue
		}
		h := b.Help()
		if h.Key == "esc" {
			h.Key = strings.Join(keys, "/")
		}
		out = append(out, key.NewBinding(key.WithKeys(keys...), key.WithHelp(h.Key, h.Desc)))
	}
	return out
}

func (m *Model) globalKeys() GlobalKeys {
	keys := m.keys
	if m.panelOpen() || m.paneTooNarrow() {
		keys.Pane.SetEnabled(false)
	}
	keys.NoPane = m.paneTooNarrow()
	return keys
}

// paneTooNarrow is true where the pane cannot show, so tab and g a / g s do nothing and are not listed.
func (m *Model) paneTooNarrow() bool { return m.width < pane.Width+layout.NarrowWidth }

func (m *Model) panelOpen() bool { return m.panel != nil }

func (m *Model) column() int {
	if m.panelOpen() {
		return max(m.space()-layout.Gutter, 0)
	}
	return ColumnWidth(m.space())
}

func (m *Model) title() string {
	if m.panelOpen() && m.panelFocus {
		return m.panel.Title()
	}
	return m.page().Title()
}

func (m *Model) pageSize() tea.WindowSizeMsg {
	h := BodyHeight(m.height)
	if m.panelOpen() {
		l, _ := layout.Split(m.column())
		return tea.WindowSizeMsg{Width: l, Height: h}
	}
	return tea.WindowSizeMsg{Width: m.column(), Height: h}
}

func (m *Model) panelSize() tea.WindowSizeMsg {
	h := BodyHeight(m.height)
	if m.fullscreen {
		return tea.WindowSizeMsg{Width: m.column(), Height: h}
	}
	_, r := layout.Split(m.column())
	return tea.WindowSizeMsg{Width: r, Height: h}
}

func (m *Model) showPanel(p common.Page) tea.Cmd {
	if !layout.PanelWide(m.space()) {
		_, cmd := m.Update(common.PushMsg{Page: p})
		m.asPanel = p
		return cmd
	}
	m.overlays = nil
	m.panel, m.asPanel = p, nil
	m.panelFocus, m.fullscreen = true, false
	return tea.Batch(p.Init(), m.resize())
}

func (m *Model) closePanelNow() {
	m.panel, m.panelFocus, m.fullscreen = nil, false, false
}

func (m *Model) closePanel() tea.Cmd {
	m.closePanelNow()
	return m.resize()
}

func (m *Model) reconcilePanel() {
	wide := layout.PanelWide(m.space())
	switch {
	case m.panelOpen() && !wide:
		m.pages = append(m.pages, m.panel)
		m.asPanel = m.panel
		m.closePanelNow()
	case !m.panelOpen() && wide && len(m.pages) > 1 && m.page() == m.asPanel:
		m.panel, m.panelFocus = m.asPanel, true
		m.asPanel = nil
		m.pages = m.pages[:len(m.pages)-1]
	}
}

func (m *Model) frameKeys() []key.Binding {
	var keys []key.Binding
	if !m.fullscreen {
		keys = append(keys, m.panelKeys.Focus)
	}
	if m.panelFocus {
		keys = append(keys, m.panelKeys.Fullscreen)
	}
	return append(keys, m.panelKeys.Close)
}

func (m *Model) focusedKeys() keymap.KeyMap {
	if !m.panelOpen() {
		return m.page().Keys()
	}
	inner := m.page().Keys()
	if m.panelFocus {
		inner = m.panel.Keys()
	}
	if m.focusedInput() {
		return inner
	}
	return panelKeyMap{inner: inner, frame: m.frameKeys()}
}

func (m *Model) focusedInput() bool {
	if m.panelOpen() && m.panelFocus {
		return m.panel.Focused()
	}
	return m.page().Focused()
}

func (m *Model) panelKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.panelOpen() || m.focusedInput() {
		return nil, false
	}
	switch {
	case key.Matches(msg, m.panelKeys.Close):
		if m.fullscreen {
			m.fullscreen = false
			return m.resize(), true
		}
		return m.closePanel(), true
	case key.Matches(msg, m.panelKeys.Focus):
		if m.fullscreen {
			var cmd tea.Cmd // the page in the panel has tab, not the frame's pane
			m.panel, cmd = m.panel.Update(msg)
			return cmd, true
		}
		m.panelFocus = !m.panelFocus
		return nil, true
	case m.panelFocus && key.Matches(msg, m.panelKeys.Fullscreen):
		m.fullscreen = !m.fullscreen
		return m.resize(), true
	}
	return nil, false
}

func (m *Model) dim(s string) string {
	if m.theme.Plain() {
		return s
	}
	const faint = "\x1b[2m"
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		l = strings.ReplaceAll(l, "\x1b[m", "\x1b[m"+faint)
		l = strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+faint)
		lines[i] = faint + l + "\x1b[m"
	}
	return strings.Join(lines, "\n")
}

func (m *Model) panelBody() string {
	if m.fullscreen {
		return m.panel.View()
	}
	left, right := m.page().View(), m.panel.View()
	if m.panelFocus {
		left = m.dim(left)
	} else {
		right = m.dim(right)
	}
	l, r := layout.Split(m.column())
	bar := "│"
	if m.panelFocus {
		bar = "┃"
	}
	divider := " " + m.theme.Fg(theme.RoleTextFaint).Render(bar) + " "
	return layout.SideBySide(left, right, l, r, divider)
}
