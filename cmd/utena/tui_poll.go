package main

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

const tuiPollEvery = 5 * time.Second

type tuiTickMsg struct{ gen int }

func tuiRetryAfter(failures int) time.Duration {
	if failures < 1 {
		return tuiPollEvery
	}
	steps := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 60 * time.Second}
	return steps[min(failures, len(steps))-1]
}

func (m *tuiModel) tickCmd() tea.Cmd {
	m.tickGen++
	gen := m.tickGen
	return tea.Tick(tuiRetryAfter(m.failures), func(time.Time) tea.Msg { return tuiTickMsg{gen: gen} })
}

func (m *tuiModel) fetchList() tea.Cmd {
	m.gen++
	m.tickGen++
	return m.listCmd(m.gen)
}

func (m *tuiModel) fetch() tea.Cmd {
	cmds := []tea.Cmd{m.fetchList()}
	if m.screen == screenItem && m.item.ans.mode != ansDone {
		cmds = append(cmds, m.showCmd(m.item.wait.id))
	}
	return tea.Batch(cmds...)
}

func (m *tuiModel) listCmd(gen int) tea.Cmd {
	src, ctx := m.src, m.ctx
	return func() tea.Msg {
		list, err := src.list(ctx, api.WorkQuery{})
		return tuiListMsg{gen: gen, list: list, err: err}
	}
}

func (m *tuiModel) showCmd(id string) tea.Cmd {
	m.showGen++
	src, ctx, gen := m.src, m.ctx, m.showGen
	return func() tea.Msg {
		resp, err := src.show(ctx, id)
		return tuiShowMsg{gen: gen, id: id, resp: resp, err: err}
	}
}

func (m *tuiModel) listReply(msg tuiListMsg) tea.Cmd {
	if msg.gen != m.gen {
		return nil
	}
	if msg.err == nil {
		m.failures = 0
		m.stale = time.Time{}
		check := m.load(msg.list)
		return tea.Batch(m.tickCmd(), check)
	}
	m.failures++
	if m.stale.IsZero() {
		m.stale = m.clock()
	}
	var apiErr *api.Error
	if errors.As(msg.err, &apiErr) && apiErr.Status == 401 {
		m.loadErr = msg.err.Error()
	} else {
		m.loadErr = fmt.Sprintf("could not refresh the work: %v", msg.err)
	}
	return m.tickCmd()
}

func (m *tuiModel) tick(msg tuiTickMsg) tea.Cmd {
	if msg.gen != m.tickGen {
		return nil
	}
	return m.fetch()
}
