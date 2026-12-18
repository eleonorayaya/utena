package store

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

type Stores struct {
	Work      *work.Store
	Artifacts *artifacts.Store
}

func (s Stores) states() []fetch.State {
	return []fetch.State{s.Work.Fetch(), s.Artifacts.Fetch()}
}

func (s Stores) Err() error {
	for _, f := range s.states() {
		if f.Err() != nil {
			return f.Err()
		}
	}
	return nil
}

func (s Stores) Offline() bool {
	for _, f := range s.states() {
		if f.Offline() {
			return true
		}
	}
	return false
}

func (s Stores) Updated() time.Time {
	var at time.Time
	for _, f := range s.states() {
		if f.At().After(at) {
			at = f.At()
		}
	}
	return at
}

func (s Stores) Retry() tea.Cmd {
	var cmds []tea.Cmd
	var cmd tea.Cmd
	if s.Work.Fetch().Err() != nil {
		*s.Work, cmd = s.Work.Refresh()
		cmds = append(cmds, cmd)
	}
	if s.Artifacts.Fetch().Err() != nil {
		*s.Artifacts, cmd = s.Artifacts.Retry()
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}
