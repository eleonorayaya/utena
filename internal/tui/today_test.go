package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

var now = time.Date(2026, 12, 14, 9, 12, 0, 0, time.UTC)

func at(d time.Duration) *time.Time { t := now.Add(-d); return &t }

func fixture() api.WorkListResponse {
	return api.WorkListResponse{
		Items: []api.WorkItem{
			{ID: "g1", Type: "goal", Status: "open", Title: "Redesign the TUI"},
			{ID: "t1", Type: "task", Status: "closed", Parent: "g1", Title: "Stories", ClosedAt: at(30 * time.Hour)},
			{ID: "t2", Type: "task", Status: "closed", Parent: "g1", Title: "Research", ClosedAt: at(2 * time.Hour)},
			{ID: "t3", Type: "task", Status: "in_progress", Parent: "g1", Title: "Design concepts", Assignee: "ws-tui-home.ux", UpdatedAt: at(12 * time.Minute)},
			{ID: "t4", Type: "task", Status: "open", Parent: "g1", Title: "Build", After: []string{"t3"}},
			{ID: "g2", Type: "goal", Status: "open", Title: "TUI refinements"},
			{ID: "u1", Type: "task", Status: "in_progress", Parent: "g2", Title: "Goal list shows status", Assignee: "ws-tui-edit.builder", UpdatedAt: at(2 * time.Hour), After: []string{"p1"}},
			{ID: "u2", Type: "task", Status: "in_progress", Parent: "g2", Title: "Vim keys", Assignee: "ws-tui-edit.builder-2", UpdatedAt: at(5 * time.Minute)},
			{ID: "g3", Type: "goal", Status: "open", Title: "Beads memory research", After: []string{"p2"}},
			{ID: "g4", Type: "goal", Status: "open", Title: "Idle goal"},
			{ID: "x1", Type: "task", Status: "open", Parent: "g4", Title: "Not started"},
			{ID: "g5", Type: "goal", Status: "closed", Title: "Old goal"},
			{ID: "y1", Type: "task", Status: "in_progress", Parent: "g5", Title: "ghost"},
		},
		WaitingOn: []api.WorkItem{
			{ID: "p1", Type: "gate", AwaitType: api.AwaitPause, Title: "Allow git push?"},
			{ID: "p2", Type: "gate", AwaitType: api.AwaitPause},
		},
	}
}

func TestBuildTodayCountsAndGoals(t *testing.T) {
	since := now.Add(-10 * time.Hour)
	d := BuildToday(fixture(), since, now)
	assert.Equal(t, 1, d.Done, "only t2 closed after since")
	assert.Equal(t, 1, d.Blocked, "u1 is paused")
	assert.Equal(t, []string{"Beads memory research"}, d.PausedGoals)
	require.Len(t, d.Goals, 2, "idle, closed and paused goals are not in progress")
	assert.Equal(t, "TUI refinements", d.Goals[0].Title, "latest activity first")
	assert.Equal(t, "Redesign the TUI", d.Goals[1].Title)
	assert.Equal(t, TodayGoal{Title: "Redesign the TUI", Done: 2, Total: 4, Line: "ux on Design concepts · 12m"}, d.Goals[1])
}

func TestBuildTodayPausedTaskLeadsTheGoalsLine(t *testing.T) {
	d := BuildToday(fixture(), now.Add(-time.Hour), now)
	g := d.Goals[0]
	assert.True(t, g.Paused)
	assert.Equal(t, "builder paused on Goal list shows status · 2h", g.Line)
	assert.Equal(t, 2, g.Total)
}

func TestBuildTodayCountsSubtasksUnderTheirGoal(t *testing.T) {
	list := api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g", Type: "goal", Status: "open", Title: "G"},
		{ID: "a", Type: "task", Status: "open", Parent: "g", Title: "A"},
		{ID: "b", Type: "task", Status: "in_progress", Parent: "a", Title: "B", UpdatedAt: at(time.Hour)},
	}}
	d := BuildToday(list, now.Add(-time.Hour), now)
	require.Len(t, d.Goals, 1)
	assert.Equal(t, 1, d.Goals[0].Total)
	assert.Equal(t, "B · 1h", d.Goals[0].Line)
}

func TestSinceText(t *testing.T) {
	assert.Equal(t, "08:00", SinceText(now.Add(-72*time.Minute), now))
	assert.Equal(t, "22:40 yesterday", SinceText(time.Date(2026, 12, 13, 22, 40, 0, 0, time.UTC), now))
	assert.Equal(t, "Mon 7 Dec", SinceText(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC), now))
}

func TestAge(t *testing.T) {
	assert.Equal(t, "now", Age(10*time.Second))
	assert.Equal(t, "12m", Age(12*time.Minute))
	assert.Equal(t, "5h", Age(5*time.Hour))
	assert.Equal(t, "3d", Age(72*time.Hour))
}

func todayModel(t *testing.T, list api.WorkListResponse, err error, w int) (*Model, *TodayPage) {
	t.Helper()
	p := NewToday(TodayOptions{
		List:  func(context.Context) (api.WorkListResponse, error) { return list, err },
		Since: now.Add(-10 * time.Hour),
		Now:   func() time.Time { return now },
	})
	m := New(Options{Root: p, NoColor: true})
	_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
	cmd := m.Init()
	require.NotNil(t, cmd)
	_, _ = m.Update(p.load()())
	return m, p
}

func screen(m *Model) string { return strings.Join(lines(m), "\n") }

func TestTodayShowsTheSinceLineAndInProgressTwoLinesPerItem(t *testing.T) {
	m, _ := todayModel(t, fixture(), nil, 120)
	s := lines(m)
	body := screen(m)
	assert.Contains(t, body, "Since 23:12 yesterday  1 done · 1 blocked")
	assert.Contains(t, body, "In progress")
	var i int
	for i = range s {
		if strings.Contains(s[i], "◐ TUI refinements") {
			break
		}
	}
	assert.Contains(t, s[i], "▍ ◐ TUI refinements", "the first row is selected")
	assert.Contains(t, s[i], "0 of 2")
	assert.Contains(t, s[i+1], "! builder paused on Goal list shows status · 2h")
	assert.Equal(t, "", strings.TrimSpace(s[i+2]))
	assert.Contains(t, s[i+3], "◐ Redesign the TUI")
	assert.Contains(t, s[i+3], "2 of 4")
	assert.Contains(t, s[i+4], "● ux on Design concepts · 12m")
	assert.Contains(t, body, "‖ Beads memory research · paused")
}

func TestTodayEmptyStates(t *testing.T) {
	m, _ := todayModel(t, api.WorkListResponse{}, nil, 100)
	body := screen(m)
	assert.Contains(t, body, "nothing new")
	assert.Contains(t, body, "Nothing is in progress.")
}

func TestTodayLoadingAndErrorAndRetry(t *testing.T) {
	p := NewToday(TodayOptions{List: func(context.Context) (api.WorkListResponse, error) {
		return api.WorkListResponse{}, errors.New("server down")
	}, Now: func() time.Time { return now }})
	m := New(Options{Root: p, NoColor: true})
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	assert.Contains(t, screen(m), "Loading…")
	_, _ = m.Update(p.load()())
	body := screen(m)
	assert.Contains(t, body, "Could not load your work: server down")
	assert.Contains(t, body, "Press r to try again.")
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	require.NotNil(t, cmd)
}

func TestSelectionMovesWithJAndKAndStaysInRange(t *testing.T) {
	m, p := todayModel(t, fixture(), nil, 120)
	press := func(s string) {
		var k tea.KeyPressMsg
		switch s {
		case "down":
			k = tea.KeyPressMsg{Code: tea.KeyDown}
		default:
			k = tea.KeyPressMsg{Code: rune(s[0]), Text: s}
		}
		_, _ = m.Update(k)
	}
	press("k")
	assert.Equal(t, 0, p.sel)
	press("j")
	assert.Equal(t, 1, p.sel)
	assert.Contains(t, screen(m), "▍ ◐ Redesign the TUI")
	press("j")
	assert.Equal(t, 1, p.sel)
	press("k")
	assert.Equal(t, 0, p.sel)
	press("down")
	assert.Equal(t, 1, p.sel)
	press("g")
	assert.Equal(t, 0, p.sel)
	press("G")
	assert.Equal(t, 1, p.sel)
}

func TestTodayAtPhoneWidthStacksAndDoesNotOverflow(t *testing.T) {
	m, _ := todayModel(t, fixture(), nil, 46)
	s := lines(m)
	body := screen(m)
	assert.Contains(t, body, "Since 23:12 yesterday\n")
	assert.Contains(t, body, "1 done · 1 blocked")
	for _, l := range s {
		assert.LessOrEqual(t, len([]rune(l)), 46, l)
	}
}

func TestTodayFitsEveryWidth(t *testing.T) {
	for w := 46; w <= 210; w += 7 {
		m, _ := todayModel(t, fixture(), nil, w)
		for _, l := range lines(m) {
			require.LessOrEqual(t, len([]rune(l)), w, "w=%d %q", w, l)
		}
	}
}
