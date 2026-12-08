package main

import (
	"errors"
	"fmt"
	"slices"
	"sync"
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
	return m.after(tuiRetryAfter(m.failures), func(time.Time) tea.Msg { return tuiTickMsg{gen: gen} })
}

func (m *tuiModel) fetchList() tea.Cmd {
	m.gen++
	m.tickGen++
	return m.listCmd(m.gen)
}

func (m *tuiModel) fetch() tea.Cmd {
	cmds := []tea.Cmd{m.fetchList()}
	if m.screen == screenItem && m.item.ans.mode != ansDone {
		cmds = append(cmds, m.showCmd(m.item.wait))
	}
	if m.screen == screenGoal {
		cmds = append(cmds, m.showCmd(m.goalItem.wait))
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

func (m *tuiModel) showCmd(w tuiWait) tea.Cmd {
	m.showGen++
	src, ctx, gen, id := m.src, m.ctx, m.showGen, w.id
	ids := artifactIDs(w)
	return func() tea.Msg {
		resp, err := src.show(ctx, id)
		msg := tuiShowMsg{gen: gen, id: id, resp: resp, err: err}
		if err != nil || src.artifacts == nil {
			return msg
		}
		lists := make([][]api.Artifact, len(ids))
		errs := make([]error, len(ids))
		var wg sync.WaitGroup
		for i, aid := range ids {
			wg.Go(func() { lists[i], errs[i] = src.artifacts(ctx, aid) })
		}
		wg.Wait()
		msg.artErr = errors.Join(errs...)
		if msg.artErr == nil {
			msg.artifacts = slices.Concat(lists...)
		}
		return msg
	}
}

// artifactIDs is the items whose artifacts w shows: its own, its task's and its goal's.
func artifactIDs(w tuiWait) []string {
	ids := []string{w.id}
	for _, other := range []string{w.task.ID, w.goal.ID} {
		if other != "" && !slices.Contains(ids, other) {
			ids = append(ids, other)
		}
	}
	return ids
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
