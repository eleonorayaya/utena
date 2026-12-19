package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestTheFrameCursorIsABarInInsertModeABlockInNormalModeAndNoneWithoutAField(t *testing.T) {
	// nothing focused: no cursor
	fake := tuitest.NewFakeWork(api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "A goal"},
		{ID: "t1", Type: "task", Status: "open", Title: "First", Parent: "g1"},
	}})
	root := func(s *store.Stores, th *theme.Theme) common.Page {
		return goalpage.New("g1", s.Work, s.Artifacts, s.Agents, "", th)
	}
	tm := teatest.NewTestModel(t, New(Options{Root: root, Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 40))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("First"))
	m := finishGoal(t, tm)
	assert.Nil(t, m.View().Cursor)

	for name, c := range map[string]struct {
		keys  []tea.KeyPressMsg
		shape tea.CursorShape
	}{
		"insert": {nil, tea.CursorBar},
		"normal": {[]tea.KeyPressMsg{tuitest.Key(tea.KeyEscape)}, tea.CursorBlock},
	} {
		t.Run(name, func(t *testing.T) {
			tm, _ := goalFrame(t)
			typeText(tm, "ab")
			for _, k := range c.keys {
				tm.Send(k)
			}
			v := finishGoal(t, tm).View()
			require.NotNil(t, v.Cursor)
			assert.Equal(t, c.shape, v.Cursor.Shape)
			assert.NotContains(t, v.Content, "utena-cursor")
			assert.NotContains(t, v.Content, "\x1b_")
			assert.Positive(t, v.Cursor.Y)
			assert.Contains(t, ansi.Strip(v.Content), "ab")
		})
	}
}
