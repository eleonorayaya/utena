package main

import (
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
)

const (
	tuiMinWidth  = 60
	tuiMinHeight = 14
)

type tuiSource struct {
	list func(ctx context.Context, q api.WorkQuery) (api.WorkListResponse, error)
	show func(ctx context.Context, id string) (api.WorkShowResponse, error)
}

type tuiOptions struct {
	theme   config.Theme
	warning string
	noColor bool
}

type tuiListMsg struct {
	list api.WorkListResponse
	err  error
}

type tuiShowMsg struct {
	id   string
	resp api.WorkShowResponse
	err  error
}

type tuiScreen int

const (
	screenNow tuiScreen = iota
	screenItem
)

type tuiItem struct {
	wait    tuiWait
	notes   string
	showErr string
}

type tuiModel struct {
	src      tuiSource
	clock    func() time.Time
	opts     tuiOptions
	keys     tuiKeys
	w, h     int
	termDark bool
	loaded   time.Time
	list     api.WorkListResponse
	data     tuiData
	sel      int
	cursor   string
	screen   tuiScreen
	item     tuiItem
	scroll   int
	help     bool
	warning  string
	loadErr  string
	notice   string
}

func newTUIModel(src tuiSource, clock func() time.Time, opts tuiOptions) *tuiModel {
	return &tuiModel{src: src, clock: clock, opts: opts, keys: newTuiKeys(), w: 80, h: 24, termDark: true, warning: opts.warning}
}

func (m *tuiModel) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (m *tuiModel) load(list api.WorkListResponse) {
	m.list = list
	m.loaded = m.clock()
	m.data = deriveTuiData(list)
	m.loadErr = ""
	if i := m.indexOf(m.cursor); i >= 0 {
		m.sel = i
	} else {
		m.sel = max(0, min(m.sel, len(m.data.waits)-1))
		m.cursor = ""
		if len(m.data.waits) > 0 {
			m.cursor = m.data.waits[m.sel].id
		}
	}
	if m.screen == screenItem {
		if i := m.indexOf(m.item.wait.id); i >= 0 {
			m.item.wait = m.data.waits[i]
		} else {
			m.screen = screenNow
			m.notice = "that item no longer waits on you"
		}
	}
}

func (m *tuiModel) indexOf(id string) int {
	for i, w := range m.data.waits {
		if w.id == id && id != "" {
			return i
		}
	}
	return -1
}

func (m *tuiModel) isDark() bool {
	switch m.opts.theme.Base {
	case "dark":
		return true
	case "light":
		return false
	}
	return m.termDark
}

func (m *tuiModel) palette() palette {
	return newPalette(m.opts.theme, m.isDark(), m.opts.noColor)
}

func (m *tuiModel) listCmd() tea.Cmd {
	src := m.src
	return func() tea.Msg {
		list, err := src.list(context.Background(), api.WorkQuery{})
		return tuiListMsg{list: list, err: err}
	}
}

func (m *tuiModel) showCmd(id string) tea.Cmd {
	src := m.src
	return func() tea.Msg {
		resp, err := src.show(context.Background(), id)
		return tuiShowMsg{id: id, resp: resp, err: err}
	}
}

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.termDark = msg.IsDark()
	case tuiListMsg:
		if msg.err != nil {
			m.loadErr = fmt.Sprintf("could not refresh the work: %v", msg.err)
			return m, nil
		}
		m.load(msg.list)
	case tuiShowMsg:
		if m.screen != screenItem || msg.id != m.item.wait.id {
			return m, nil
		}
		if msg.err != nil {
			m.item.showErr = fmt.Sprintf("could not read the item: %v", msg.err)
			return m, nil
		}
		m.item.showErr = ""
		m.item.notes = msg.resp.Item.Notes
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *tuiModel) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.warning = ""
	m.notice = ""
	switch {
	case key.Matches(k, m.keys.quit):
		return m, tea.Quit
	case key.Matches(k, m.keys.redraw):
		return m, tea.ClearScreen
	case key.Matches(k, m.keys.help):
		m.help = !m.help
		return m, nil
	case m.help:
		if key.Matches(k, m.keys.back) {
			m.help = false
		}
		return m, nil
	case key.Matches(k, m.keys.refresh):
		if m.screen == screenItem {
			return m, tea.Batch(m.listCmd(), m.showCmd(m.item.wait.id))
		}
		return m, m.listCmd()
	}
	if m.screen == screenItem {
		return m.itemKey(k)
	}
	return m.nowKey(k)
}

func (m *tuiModel) nowKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(k, m.keys.up):
		m.moveTo(m.sel - 1)
	case key.Matches(k, m.keys.down):
		m.moveTo(m.sel + 1)
	case key.Matches(k, m.keys.open):
		return m, m.openItem(m.sel)
	}
	return m, nil
}

func (m *tuiModel) itemKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	page := max(m.h/2, 1)
	switch {
	case key.Matches(k, m.keys.back):
		m.screen = screenNow
	case key.Matches(k, m.keys.up):
		return m, m.openItem(m.sel - 1)
	case key.Matches(k, m.keys.down):
		return m, m.openItem(m.sel + 1)
	case key.Matches(k, m.keys.pageUp):
		m.scroll = max(m.scroll-page, 0)
	case key.Matches(k, m.keys.pageDn):
		m.scroll = min(m.scroll+page, m.itemMaxScroll())
	case key.Matches(k, m.keys.top):
		m.scroll = 0
	case key.Matches(k, m.keys.bottom):
		m.scroll = m.itemMaxScroll()
	}
	return m, nil
}

func (m *tuiModel) moveTo(i int) {
	if len(m.data.waits) == 0 {
		return
	}
	m.sel = max(0, min(i, len(m.data.waits)-1))
	m.cursor = m.data.waits[m.sel].id
}

func (m *tuiModel) openItem(i int) tea.Cmd {
	if i < 0 || i >= len(m.data.waits) {
		return nil
	}
	m.moveTo(i)
	m.screen = screenItem
	m.scroll = 0
	m.item = tuiItem{wait: m.data.waits[m.sel]}
	return m.showCmd(m.item.wait.id)
}
