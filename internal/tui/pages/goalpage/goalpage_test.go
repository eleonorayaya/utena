package goalpage_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal", Description: "Make it work.", Acceptance: "It works."},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1"},
		{ID: "t3", Type: "task", Status: "open", Title: "Other goal's task", Parent: "g2"},
	}
}

func host(th *theme.Theme, id string, sent *[]tea.Msg) *tuitest.Host {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	var page common.Page = goalpage.New(id)
	c := common.Context{Theme: th, Work: s}
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			page, cmd = page.Update(msg, c)
			if cmd != nil && sent != nil {
				*sent = append(*sent, cmd())
			}
			return nil
		},
		Draw: func(t *theme.Theme) string { return page.View(common.Context{Theme: t, Work: s}) },
	}
}

func text(t *testing.T, id string, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	got, ok := tuitest.Run(t, host(tuitest.PlainTheme(), id, &sent), 80, 14, append([]tea.Msg{tea.WindowSizeMsg{Width: 80, Height: 12}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(got.Frame()), sent
}

func TestGoalPageGolden(t *testing.T) {
	tuitest.Golden(t, "goal", host(tuitest.Theme(), "g1", nil), tea.WindowSizeMsg{Width: 80, Height: 12}, tuitest.Key('j'))
}

func TestJAndKMoveOverTheTasksAndStopAtTheEnds(t *testing.T) {
	got, _ := text(t, "g1", tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'))
	assert.Contains(t, got, "▸ Test it")
	got, _ = text(t, "g1", tuitest.Key('j'), tuitest.Key('k'), tuitest.Key('k'))
	assert.Contains(t, got, "▸ Build it")
	assert.NotContains(t, got, "Other goal's task")
}

func TestEnterAsksTheFrameToOpenTheSelectedTask(t *testing.T) {
	_, sent := text(t, "g1", tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t2"}}, sent)
}

func TestASelectMsgMovesTheCursor(t *testing.T) {
	got, _ := text(t, "g1", common.SelectMsg{ID: "t2"})
	assert.Contains(t, got, "▸ Test it")
}

func TestEscAsksTheFrameToGoBack(t *testing.T) {
	_, sent := text(t, "g1", tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, sent)
}

func TestAGoalTheStoreDoesNotHaveIsSaidPlainly(t *testing.T) {
	got, _ := text(t, "gone")
	assert.Equal(t, "No goal gone.", got)
}
