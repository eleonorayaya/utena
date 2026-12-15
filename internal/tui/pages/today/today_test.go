package today_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/today"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var (
	now  = time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)
	last = time.Date(2026, 12, 14, 22, 40, 0, 0, time.UTC)
)

func ago(d time.Duration) *time.Time {
	t := now.Add(-d)
	return &t
}

func list() api.WorkListResponse {
	return api.WorkListResponse{
		Items: []api.WorkItem{
			{ID: "g1", Type: "goal", Status: "open", Title: "Agent identity"},
			{ID: "g2", Type: "goal", Status: "open", Title: "TUI refinements"},
			{ID: "a", Type: "task", Parent: "g1", Status: "closed", ClosedAt: ago(3 * time.Hour)},
			{ID: "b", Type: "task", Parent: "g1", Title: "Word list", Status: "in_progress", Assignee: "ws-id.builder", UpdatedAt: ago(12 * time.Minute)},
			{ID: "c", Type: "task", Parent: "g2", Title: "Goal list shows status", Status: "in_progress", Assignee: "ws-tui.builder", UpdatedAt: ago(2 * time.Hour), After: []string{"p"}},
		},
		WaitingOn: []api.WorkItem{{ID: "p", AwaitType: api.AwaitPause, CreatedAt: ago(time.Hour)}},
	}
}

func store(l api.WorkListResponse, err error) work.Store {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: l, Err: err})
	return s
}

func host(th *theme.Theme, w work.Store) *tuitest.Host {
	var p common.Page = today.New(last, func() time.Time { return now })
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			p, cmd = p.Update(common.Context{Theme: th, Work: w}, msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return p.View(common.Context{Theme: t, Work: w}) },
	}
}

func text(t *testing.T, w work.Store, width int, msgs ...tea.Msg) string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), w), width, 24, msgs...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(h.Frame())
}

func TestTodayGolden(t *testing.T) {
	tuitest.Golden(t, "in-progress", host(tuitest.Theme(), store(list(), nil)), tuitest.Key('j'))
	tuitest.GoldenAt(t, "in-progress", 46, host(tuitest.Theme(), store(list(), nil)))
}

func TestTheSelectionMovesWithJAndKAndStaysInTheList(t *testing.T) {
	w := store(list(), nil)
	bar := func(s string) int {
		for i, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(l, "▍") {
				return i
			}
		}
		return -1
	}
	first := bar(text(t, w, 80))
	second := bar(text(t, w, 80, tuitest.Key('j')))
	assert.Greater(t, first, 0)
	assert.Greater(t, second, first)
	assert.Equal(t, second, bar(text(t, w, 80, tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'))))
	assert.Equal(t, first, bar(text(t, w, 80, tuitest.Key('j'), tuitest.Key('k'), tuitest.Key('k'))))
}

func TestBeforeTheListArrivesTodayIsLoading(t *testing.T) {
	assert.Equal(t, "Loading…", text(t, work.New(nil), 80))
}

func TestAFailedReadSaysSoAndKeepsTheLastList(t *testing.T) {
	assert.Equal(t, "Could not read your work: no server\nutena tries again every 15 seconds.", strings.TrimSpace(text(t, store(api.WorkListResponse{}, errors.New("no server")), 80)))
	w, _ := store(list(), nil).Update(work.Listed{Err: errors.New("no server")})
	out := text(t, w, 80)
	assert.Contains(t, out, "Could not read your work")
	assert.Contains(t, out, "Agent identity")
}

func TestWithNothingInProgressTodayStillHasTheSinceLine(t *testing.T) {
	out := text(t, store(api.WorkListResponse{}, nil), 80)
	assert.Contains(t, out, "Since 22:40 yesterday  nothing new")
	assert.Contains(t, out, "Nothing is in progress.")
}
