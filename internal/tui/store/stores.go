// Package store holds the stores the frame owns, as one value the frame hands to the root page and the routes.
package store

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/fetch"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// Stores are the frame's stores. A page takes from it only the stores it reads, at construction. Err, Offline,
// Updated and Retry leave Agents out: its read errors are shown in the pane.
type Stores struct {
	Work      *work.Store
	Artifacts *artifacts.Store
	Comments  *comments.Store
	Projects  *projects.Store
	Agents    *agents.Store
	Diff      *diff.Store
}

func (s Stores) states() []fetch.State {
	return []fetch.State{s.Work.Fetch(), s.Artifacts.Fetch(), s.Comments.Fetch(), s.Projects.Fetch()}
}

// Err is the first error among the stores' reads; nil when none failed.
func (s Stores) Err() error {
	for _, f := range s.states() {
		if f.Err() != nil {
			return f.Err()
		}
	}
	return nil
}

// Offline reports whether any read could not reach the server.
func (s Stores) Offline() bool {
	for _, f := range s.states() {
		if f.Offline() {
			return true
		}
	}
	return false
}

// Updated is the latest good read of any store; zero before the first.
func (s Stores) Updated() time.Time {
	var at time.Time
	for _, f := range s.states() {
		if f.At().After(at) {
			at = f.At()
		}
	}
	return at
}

// Retry reads again in the stores whose last read failed, and in no other.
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
	if s.Comments.Fetch().Err() != nil {
		*s.Comments, cmd = s.Comments.Retry()
		cmds = append(cmds, cmd)
	}
	if s.Projects.Fetch().Err() != nil {
		*s.Projects, cmd = s.Projects.List()
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}
