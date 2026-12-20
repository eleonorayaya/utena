package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

const focusDiff = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n keep\n-old line\n+new line\n"

// openDiffEditor shows the diff page in the panel and opens its inline comment editor.
func openDiffEditor(t *testing.T) *Model {
	fake := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "diff-utena", Body: focusDiff, ContentType: diff.ContentType}}})
	m := sized(New(Options{Root: root(&testPage{}), Artifacts: fake, Diff: fake, NoColor: true}), 160, 40)
	p := diffpage.New("t1", m.stores.Diff, m.theme).WithComments(m.stores.Comments)
	deliverAll(m, func() tea.Msg { return common.ShowPanelMsg{Page: p} })
	runAll(m, p.Init())
	require.NotNil(t, m.panel)
	deliverAll(m, send(m, "j"))
	deliverAll(m, send(m, "c"))
	return m
}

// openSendBackForm opens the send back form of the task page (goal false) or the goal page.
func openSendBackForm(t *testing.T, goal bool) *Model {
	m := New(Options{Root: root(&testPage{}), Work: tuitest.NewFakeWork(tuitest.Approvals(1)), NoColor: true, Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
		"task": func(id string, s *store.Stores, th *theme.Theme) common.Page {
			return taskpage.New(id, s.Work, s.Artifacts, s.Comments, s.Diff, th)
		},
		"goal": func(id string, s *store.Stores, th *theme.Theme) common.Page {
			return goalpage.New(id, s.Work, s.Artifacts, s.Agents, "", th)
		},
	}})
	sized(m, 100, 30)
	l := tuitest.Approvals(1)
	if goal {
		l.Items[0].Parent = "g1"
		l.Items = append(l.Items, api.WorkItem{ID: "g1", Type: "goal", Status: "open", Title: "Goal"})
	}
	_, _ = m.Update(work.Identified{Principal: "owner"})
	_, _ = m.Update(work.Listed{List: l})
	route, id := "task", "ut-1"
	if goal {
		route, id = "goal", "g1"
	}
	_, cmd := m.Update(common.OpenMsg{Route: route, ID: id})
	runAll(m, cmd)
	deliverAll(m, send(m, "s"))
	return m
}

// TestEveryTextFieldTakesTheFrameKeys types the keys the frame owns into each page's open text field: they are text,
// and no route opens, no help shows, and the pane and the program stay as they were.
func TestEveryTextFieldTakesTheFrameKeys(t *testing.T) {
	cases := map[string]func(*testing.T) *Model{
		"diff editor":    openDiffEditor,
		"reader editor":  func(t *testing.T) *Model { m := openComments(t, 160); deliverAll(m, send(m, "c")); return m },
		"task send back": func(t *testing.T) *Model { return openSendBackForm(t, false) },
		"goal send back": func(t *testing.T) *Model { return openSendBackForm(t, true) },
		"agent message form": func(t *testing.T) *Model {
			m := answerModel(tuitest.NewFakeAgents())
			openBlocked(t, m)
			send(m, "m")
			return m
		},
	}
	for name, open := range cases {
		t.Run(name, func(t *testing.T) {
			m := open(t)
			require.True(t, m.focusedInput(), "the page reports its text field")
			pages, pane := len(m.pages), m.paneOpen
			for _, k := range []string{"g", "g", "q", "?", "tab", "x"} {
				deliverAll(m, send(m, k))
			}
			assert.True(t, m.focusedInput())
			assert.Len(t, m.pages, pages, "no route opened")
			assert.Equal(t, pane, m.paneOpen, "tab did not toggle the pane")
			assert.Empty(t, m.overlays, "? did not open help")
			assert.Contains(t, all(m), "gg", "the keys were typed")
		})
	}
}
