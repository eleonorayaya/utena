package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

type tuiCtxKey struct{}

func typeText(m *tuiModel, text string) {
	for _, r := range text {
		press(m, string(r))
	}
}

func viewHas(t *testing.T, view string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q\n%s", want, view)
		}
	}
}

func TestTUIRetryAfter_BacksOffFiveTenTwentyFortySixty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		failures int
		want     time.Duration
	}{
		{0, 5 * time.Second},
		{1, 5 * time.Second},
		{2, 10 * time.Second},
		{3, 20 * time.Second},
		{4, 40 * time.Second},
		{5, 60 * time.Second},
		{6, 60 * time.Second},
		{40, 60 * time.Second},
	}
	for _, tt := range tests {
		equal(t, tt.want, tuiRetryAfter(tt.failures))
	}
}

func TestTUIModel_ATickPollsOnceAndAStaleTickIsIgnored(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	m.Init()
	live := m.tickGen

	_, cmd := m.Update(tuiTickMsg{gen: live - 1})
	if cmd != nil {
		t.Error("an old tick started a fetch")
	}
	_, cmd = m.Update(tuiTickMsg{gen: live})
	settle(m, cmd)
	equal(t, 1, f.lists)
	equal(t, 0, len(f.shows))
	if m.tickGen == live {
		t.Error("the next tick was not scheduled after the reply")
	}
	_, cmd = m.Update(tuiTickMsg{gen: live})
	if cmd != nil {
		t.Error("the spent tick started another fetch")
	}
}

func TestTUIModel_ATickOnAnItemReadsTheItemToo(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	m.Init()
	_, cmd := m.Update(tuiTickMsg{gen: m.tickGen})
	settle(m, cmd)
	equal(t, 1, f.lists)
	equal(t, []string{"ut-p3.1", "ut-p3.1"}, f.shows)
}

func TestTUIModel_AReplyOfAnOlderGenerationIsIgnored(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "r")
	press(m, "r")
	equal(t, 2, m.gen)
	other := api.WorkListResponse{}
	m.Update(tuiListMsg{gen: 1, list: other})
	equal(t, 3, len(m.data.waits))
	m.Update(tuiListMsg{gen: 2, list: other})
	equal(t, 0, len(m.data.waits))
}

func TestTUIModel_AFailedPollKeepsTheListMarksItStaleAndRecovers(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), listErr: errors.New("connection refused")}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "r"))
	equal(t, 1, m.failures)
	view := plain(m)
	viewHas(t, view, "STALE since 14:33:00", "could not refresh the work: connection refused", "Find the login server from the server address?")

	settle(m, press(m, "r"))
	equal(t, 2, m.failures)
	equal(t, 10*time.Second, tuiRetryAfter(m.failures))
	viewHas(t, plain(m), "STALE since 14:33:00")

	f.listErr = nil
	settle(m, press(m, "r"))
	equal(t, 0, m.failures)
	view = plain(m)
	if strings.Contains(view, "STALE") || strings.Contains(view, "could not refresh") {
		t.Errorf("the stale state stays after a good poll\n%s", view)
	}
}

func TestTUIModel_AStaleScreenIsDimWithColour(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), listErr: errors.New("down")}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	live := strings.Count(m.View().Content, "\x1b[")
	settle(m, press(m, "r"))
	stale := strings.Count(m.View().Content, "\x1b[")
	if stale >= live {
		t.Errorf("the stale body keeps its colours (%d escapes, %d before)", stale, live)
	}
}

func TestTUIModel_A401ShowsTheClientsMessageAndRetriesAsAnyFailure(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), listErr: &api.Error{Status: 401, Message: "the server refused the token: set it with utena config set token"}}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "r"))
	view := plain(m)
	viewHas(t, view, "the server refused the token: set it with utena config set token", "STALE since")
	if strings.Contains(view, "could not refresh the work: the server refused") {
		t.Errorf("the 401 text is wrapped in the generic prefix\n%s", view)
	}
	equal(t, 1, m.failures)
}

func TestTUIModel_TheFetchesCarryTheCommandContext(t *testing.T) {
	t.Parallel()

	ctx := context.WithValue(context.Background(), tuiCtxKey{}, "command")
	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{ctx: ctx}, 120, 35)
	settle(m, press(m, "enter"))
	settle(m, press(m, "r"))
	if len(f.ctxs) == 0 || f.ctxs[0].Value(tuiCtxKey{}) != "command" {
		t.Errorf("the list fetch did not get the command context: %v", f.ctxs)
	}
}

func TestTUIModel_TheHeaderClockFollowsTheClockAndAgesFollowIt(t *testing.T) {
	t.Parallel()

	now := tuiClockAt
	f := &tuiFake{list: tuiFixture()}
	m := newTUIModel(f.source(), func() time.Time { return now }, tuiOptions{})
	m.load(f.list)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	viewHas(t, plain(m), "14:33", "waiting 5 h")
	now = now.Add(2 * time.Hour)
	viewHas(t, plain(m), "16:33", "waiting 7 h")
}

func TestTUIModel_SeenIsKeptFromTheFirstLoadWhenTheServerSendsNoTime(t *testing.T) {
	t.Parallel()

	now := tuiClockAt
	list := api.WorkListResponse{WaitingOn: []api.WorkItem{{ID: "ut-p1.1", Title: "Keep the limit?", Type: "gate", Status: "open", AwaitType: "human"}}}
	f := &tuiFake{list: list}
	m := newTUIModel(f.source(), func() time.Time { return now }, tuiOptions{})
	m.load(list)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	settle(m, press(m, "enter"))
	viewHas(t, plain(m), "seen 14:33")
	now = now.Add(time.Hour)
	m.load(list)
	viewHas(t, plain(m), "seen 14:33")
}

func TestTUIModel_GoalsAndGoalPageMatchTheGoldens(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, w, h)
		press(m, "g")
		goals := plain(m)
		checkShape(t, goals, w, h)
		golden(t, fmt.Sprintf("tui_goals_%dx%d", w, h), goals)

		press(m, "enter")
		goal := plain(m)
		checkShape(t, goal, w, h)
		golden(t, fmt.Sprintf("tui_goal_%dx%d", w, h), goal)
	}
}

func TestTUIModel_TheGoalPageListsTasksInAfterOrderAndOpensAnItem(t *testing.T) {
	t.Parallel()

	task := func(id, title string, after ...string) api.WorkItem {
		return api.WorkItem{ID: id, Title: title, Type: "task", Status: "open", Parent: "ut-o", After: after, Assignee: "someone", CreatedAt: ago(time.Hour)}
	}
	list := api.WorkListResponse{Items: []api.WorkItem{
		{ID: "ut-o", Title: "A Goal", Type: "goal", Status: "open"},
		task("ut-o.1", "Third", "ut-o.2"), task("ut-o.2", "Second", "ut-o.3"), task("ut-o.3", "First"),
	}}
	f := &tuiFake{list: list}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "enter")
	var titles []string
	for _, tk := range m.visTasks() {
		titles = append(titles, tk.item.Title)
	}
	equal(t, []string{"First", "Second", "Third"}, titles)
	viewHas(t, plain(m), "A Goal", "someone")

	press(m, "down")
	settle(m, press(m, "enter"))
	equal(t, screenItem, m.screen)
	equal(t, []string{"ut-o.2"}, f.shows)
	viewHas(t, plain(m), "Second", "ut-o.2")

	settle(m, press(m, "down"))
	equal(t, []string{"ut-o.2"}, f.shows)
	viewHas(t, plain(m), "Second")

	press(m, "esc")
	equal(t, screenGoal, m.screen)
	equal(t, "ut-o.2", m.tasks.id)
	press(m, "esc")
	equal(t, screenGoals, m.screen)
}

func TestTUIModel_NowGoalsAndTabsMoveBetweenTheScreens(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	press(m, "g")
	equal(t, screenGoals, m.screen)
	press(m, "n")
	equal(t, screenNow, m.screen)
	press(m, "tab")
	equal(t, screenGoals, m.screen)
	press(m, "shift+tab")
	equal(t, screenNow, m.screen)
	press(m, "g")
	press(m, "enter")
	press(m, "g")
	equal(t, screenGoals, m.screen)
}

func TestTUIModel_FilterIsCaseInsensitiveOverTheLoadedTitlesAndEscClearsIt(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	press(m, "/")
	typeText(m, "LOGIN")
	view := plain(m)
	viewHas(t, view, "TO APPROVE  1", "Find the login server from the server address?", "/LOGIN")
	if strings.Contains(view, "Make approvals") {
		t.Errorf("the filter keeps a title that does not match\n%s", view)
	}
	press(m, "enter")
	viewHas(t, plain(m), "filter: LOGIN (esc clears)")
	equal(t, "ut-p3.1", m.now.id)
	press(m, "esc")
	equal(t, "", m.filter)
	viewHas(t, plain(m), "TO APPROVE  3")
}

func TestTUIModel_WhileFilteringQAndQuestionMarkAreText(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	press(m, "/")
	if cmd := press(m, "q"); cmd != nil {
		t.Error("q quit while a filter was being typed")
	}
	press(m, "?")
	equal(t, "q?", m.filter)
	equal(t, false, m.help)
	press(m, "backspace")
	equal(t, "q", m.filter)
	press(m, "backspace")
	press(m, "backspace")
	equal(t, false, m.filtering)
	if cmd := press(m, "ctrl+c"); cmd == nil {
		t.Error("ctrl+c did not quit")
	}
}

func TestTUIModel_FilterAppliesToGoalsAndMatchesTaskNotes(t *testing.T) {
	t.Parallel()

	list := tuiFixture()
	for i := range list.Items {
		if list.Items[i].ID == "ut-p7.1" {
			list.Items[i].Notes = "Needs the widget migration"
		}
	}
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "/")
	typeText(m, "dash")
	viewHas(t, plain(m), "GOALS  1", "Dashboard")
	press(m, "esc")
	press(m, "/")
	typeText(m, "zzz")
	viewHas(t, plain(m), "GOALS  0", "No match.")
	press(m, "esc")
	press(m, "esc")
	press(m, "g")
	press(m, "enter")
	press(m, "/")
	typeText(m, "no such task")
	viewHas(t, plain(m), "No match.")
	assert.NotContains(t, plain(m), "TASKS")
	press(m, "esc")
	viewHas(t, plain(m), "TASKS")
}

func TestTUIModel_ChangedRowsGetNoStar(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	if strings.Contains(plain(m), "* ▸") {
		t.Fatal("a row is marked before anything changed")
	}
	changed := tuiFixture()
	for i := range changed.Items {
		if changed.Items[i].ID == "ut-p5.1" {
			changed.Items[i].After = []string{"ut-gz"}
		}
	}
	changed.WaitingOn = append(changed.WaitingOn, api.WorkItem{ID: "ut-gz", Title: "Waiting for a decision", Type: "gate", Status: "open", AwaitType: api.AwaitPause})
	f.list = changed
	settle(m, press(m, "r"))
	if strings.Contains(plain(m), "* ▸") {
		t.Errorf("a changed row gets no * (one needs-you signal, nothing in column 0)\n%s", plain(m))
	}
}

func TestTUIModel_TheGoalPageGoesBackToGoalsWhenTheGoalVanishes(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "enter")
	equal(t, screenGoal, m.screen)
	f.list = api.WorkListResponse{}
	settle(m, press(m, "r"))
	equal(t, screenGoals, m.screen)
	viewHas(t, plain(m), "that Goal is no longer listed")
}

func TestTUIModel_ATaskItemFromAGoalThatLeavesTheListGoesBackWithANotice(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "enter")
	settle(m, press(m, "enter"))
	equal(t, screenItem, m.screen)
	next := tuiFixture()
	next.Items = next.Items[:8]
	next.ToApprove = nil
	f.list = next
	settle(m, press(m, "r"))
	equal(t, screenGoal, m.screen)
	viewHas(t, plain(m), "that item is no longer listed")
}

func lookFixture() api.WorkListResponse {
	task := func(id string, mods ...func(*api.WorkItem)) api.WorkItem {
		it := api.WorkItem{ID: id, Title: "Task " + id, Type: "task", Status: "open", Parent: "ut-l1", Projects: []string{"demo"}, CreatedAt: ago(time.Hour)}
		for _, mod := range mods {
			mod(&it)
		}
		return it
	}
	gate := func(id string, tags ...string) api.WorkItem {
		return api.WorkItem{ID: id, Title: "Gate " + id, Type: "gate", Status: "open", AwaitType: "human", Tags: tags, CreatedAt: ago(time.Hour)}
	}
	list := api.WorkListResponse{
		Items: []api.WorkItem{
			{ID: "ut-l1", Title: "Look goal", Type: "goal", Status: "open", Projects: []string{"demo"}, CreatedAt: ago(48 * time.Hour)},
			task("ut-l1.1"),
			task("ut-l1.2", func(it *api.WorkItem) { it.Status, it.Assignee = "in_progress", "ws.agent" }),
			task("ut-l1.3", func(it *api.WorkItem) { it.Status, it.Assignee = "in_progress", "person:ann" }),
			task("ut-l1.4", func(it *api.WorkItem) { it.After = []string{"ut-l1.1"} }),
			task("ut-l1.5", func(it *api.WorkItem) { it.After = []string{"ut-lp"}; it.Assignee = "ws.stuck" }),
			task("ut-l1.6", func(it *api.WorkItem) { it.Done, it.Approver = true, "person:ann" }),
			task("ut-l1.7", func(it *api.WorkItem) { it.After = []string{"ut-gp"} }),
			task("ut-l1.8", func(it *api.WorkItem) { it.Tags = []string{"owner"} }),
			task("ut-l1.9", func(it *api.WorkItem) {
				it.Tags = []string{"owner"}
				it.Status, it.Assignee = "in_progress", "ws.agent"
			}),
		},
		WaitingOn: []api.WorkItem{gate("ut-gp"), {ID: "ut-lp", Title: "Waiting for the vendor", Type: "gate", Status: "open", AwaitType: api.AwaitPause, CreatedAt: ago(time.Hour)}},
	}
	for _, it := range list.Items {
		if it.Done {
			list.ToApprove = append(list.ToApprove, it)
		}
	}
	return list
}

func lookRow(t *testing.T, view, title string) string {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, title) {
			return l
		}
	}
	t.Fatalf("no row %q in\n%s", title, view)
	return ""
}

// lookRows is the row of view that holds title and the line under it: a Home row is two lines.
func lookRows(t *testing.T, view, title string) (first, second string) {
	t.Helper()
	lines := strings.Split(view, "\n")
	for i, l := range lines {
		if strings.Contains(l, title) && i+1 < len(lines) {
			return l, lines[i+1]
		}
	}
	t.Fatalf("no row %q in\n%s", title, view)
	return "", ""
}

func TestTUIModel_TaskRowsShowOnlyTheWordsOfTheTable(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: lookFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	view := plain(m)
	viewHas(t, view, "Tasks open")
	assert.NotContains(t, view, "for you", "a goal row carries no count of what is for me")
	press(m, "space")
	assert.NotContains(t, plain(m), tuiWaitsLegend)
	press(m, "enter")
	view = plain(m)
	assert.NotContains(t, view, tuiWaitsLegend)
	for title, want := range map[string]string{
		"Task ut-l1.1": "",
		"Task ut-l1.2": "●",
		"Task ut-l1.3": "●",
		"Task ut-l1.5": "",
		"Task ut-l1.6": "to approve",
		"Task ut-l1.8": "to do",
		"Task ut-l1.9": "to do",
	} {
		row := lookRow(t, view, title)
		if want == "" {
			assert.NotContains(t, row, "●", title)
		} else {
			assert.Contains(t, row, want, title)
		}
	}
	// A task that waits on an outside wait is a quiet ⊘ row: not mine to do.
	outsideWaiter := lookRow(t, view, "Task ut-l1.7")
	assert.Contains(t, outsideWaiter, "⊘")
	assert.NotContains(t, outsideWaiter, "to do")
	assert.NotContains(t, lookRow(t, view, "Task ut-l1.2"), "working")
	assert.Contains(t, lookRow(t, view, "Task ut-l1.2"), "agent")
	assert.NotContains(t, lookRow(t, view, "Task ut-l1.2"), "ws.")
	assert.Contains(t, lookRow(t, view, "Task ut-l1.3"), "you")
	assert.NotContains(t, lookRow(t, view, "Task ut-l1.3"), "person:")
	assert.Contains(t, lookRow(t, view, "Task ut-l1.5"), "stuck")
	assert.NotContains(t, lookRow(t, view, "Task ut-l1.5"), "paused", "the PAUSED section says it, the row does not")
	assert.Greater(t, strings.Index(view, "Task ut-l1.5"), strings.Index(view, "PAUSED"), "a paused task is only in PAUSED, at the bottom")
	assert.NotContains(t, lookRow(t, view, "Task ut-l1.1"), "agent")
	waiting := strings.TrimSpace(lookRow(t, view, "Task ut-l1.4"))
	assert.True(t, strings.HasPrefix(strings.TrimPrefix(waiting, "› "), "⊘ Task ut-l1.4"), waiting)
	assert.NotContains(t, waiting, "waiting")
}

func TestTUIModel_AGoalRowShowsNoCountsAtZeroAndNoLegendWithoutAWaitingTask(t *testing.T) {
	t.Parallel()

	list := tuiFixture()
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 120, 35)
	press(m, "g")
	view := plain(m)
	assert.NotContains(t, view, tuiWaitsLegend)
	assert.NotContains(t, view, "0 open")
	assert.NotContains(t, view, "0 for you")
	assert.NotContains(t, lookRow(t, view, "Mobile client"), "for you")
	press(m, "enter")
	assert.NotContains(t, plain(m), tuiWaitsLegend)
}

var sgrSeq = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// sgrParams returns the parameters of the first SGR sequence in s.
func sgrParams(s string) string {
	if m := sgrSeq.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// sgrHasBackground reports whether any SGR sequence in s sets a background
// colour. lipgloss joins parameters into one sequence, so the background code
// is not at the start of it: each parameter is walked, skipping the operands
// of the extended colour forms.
func sgrHasBackground(s string) bool {
	for _, m := range sgrSeq.FindAllStringSubmatch(s, -1) {
		params := strings.Split(m[1], ";")
		for i := 0; i < len(params); i++ {
			n, _ := strconv.Atoi(params[i])
			switch {
			case n == 38 || n == 58:
				if i+1 < len(params) && params[i+1] == "2" {
					i += 4
				} else {
					i += 2
				}
			case n == 48, n >= 40 && n <= 47, n >= 100 && n <= 107:
				return true
			}
		}
	}
	return false
}

func TestTUIModel_SelectionIsAGutterMarkNotABackground(t *testing.T) {
	t.Parallel()

	for _, screen := range []string{"g", "enter"} {
		m := newTestModel(&tuiFake{list: lookFixture()}, tuiOptions{}, 120, 35)
		press(m, "g")
		if screen == "enter" {
			press(m, "enter")
		}
		raw := m.View().Content
		_, body, _ := strings.Cut(raw, "\n") // the first line is the header bar, which has a background
		assert.False(t, sgrHasBackground(body), screen)
		p := m.palette()
		accentBold := sgrParams(lipgloss.NewStyle().Bold(true).Foreground(p.accent).Render("x"))
		assert.NotEmpty(t, accentBold, screen)
		selRow := ""
		for _, l := range strings.Split(body, "\n") {
			if strings.HasPrefix(strings.TrimLeft(ansi.Strip(l), " "), "›") {
				selRow = l
			}
		}
		assert.Contains(t, selRow, "\x1b["+accentBold+"m›", screen+": the selected row is bold in the accent")
		sel := 0
		for _, l := range strings.Split(ansi.Strip(raw), "\n") {
			if strings.HasPrefix(strings.TrimLeft(l, " "), "›") {
				sel++
			}
		}
		assert.Equal(t, 1, sel, screen)
	}
}

func TestTUIModel_PlainModeShowsTheSelectionAsTheGutterMarkOnly(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: lookFixture()}, tuiOptions{noColor: true}, 80, 24)
	press(m, "g")
	raw := m.View().Content
	assert.NotContains(t, raw, "\x1b[")
	assert.Contains(t, raw, "› ▸ Look goal")
	golden(t, "tui_goals_plain_80x24", raw)
}

func homeFixture() api.WorkListResponse {
	list := lookFixture()
	editTask(&list, "ut-l1.6", func(it *api.WorkItem) { it.Links = []string{"docs/plan.md"} })
	for i := range list.Items {
		it := &list.Items[i]
		switch it.ID {
		case "ut-l1.5":
			it.Assignee = ""
		case "ut-l1.8":
			it.CreatedAt = ago(3 * time.Hour)
		case "ut-l1.9":
			it.CreatedAt = ago(2 * time.Hour)
		}
	}
	return list
}

func TestTUIModel_HomeHasThreeBlocksAndEachKindLandsInTheRightOne(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: homeFixture()}, tuiOptions{}, 120, 35)
	approve, todo, working, outside, paused := m.visHome()
	equal(t, []string{"ut-l1.6"}, waitIDs(approve))
	equal(t, []string{"ut-l1.8", "ut-l1.9"}, waitIDs(todo), "oldest first, an owner task with an assignee once")
	equal(t, []string{"ut-gp"}, waitIDs(outside), "an outside wait is never a To do row")
	equal(t, []string{"ut-l1.2", "ut-l1.3"}, waitIDs(working))
	equal(t, []string{"ut-l1.5"}, waitIDs(paused))
	equal(t, []string{"ut-l1.6", "ut-l1.8", "ut-l1.9", "ut-l1.2", "ut-l1.3", "ut-gp", "ut-l1.5"}, waitIDs(m.visWaits()))
	view := plain(m)
	viewHas(t, view, "TO APPROVE  1", "TO DO  2", "WORKING NOW  2", "WAITING OUTSIDE  1", "PAUSED  1", "⧖ Gate ut-gp", "1 to approve · 2 to do")
	assert.NotContains(t, view, "wait on you")
	assert.Equal(t, 1, strings.Count(view, "Task ut-l1.9"))
	assert.Less(t, strings.Index(view, "TO APPROVE"), strings.Index(view, "TO DO"))
	assert.Less(t, strings.Index(view, "TO DO"), strings.Index(view, "WORKING NOW"))
	title, agent := lookRows(t, view, "Task ut-l1.2")
	assert.NotContains(t, title, "agent", "who and where are on the context line")
	assert.Contains(t, agent, "agent · ws · Look goal")
	_, person := lookRows(t, view, "Task ut-l1.3")
	assert.Contains(t, person, "you · Look goal", "the signed-in person is you")
	assert.NotContains(t, person, "ann")
	assert.NotContains(t, person, "ws")
	assert.NotContains(t, person, "paused")
	stuck := lookRow(t, view, "Task ut-l1.5")
	assert.NotContains(t, stuck, "paused", "the section says it")
	assert.Greater(t, strings.Index(view, "Task ut-l1.5"), strings.Index(view, "PAUSED"))
	assert.NotContains(t, lookRow(t, view, "Task ut-l1.2"), "paused")
	assert.Contains(t, view, "▤")
}

func TestTUIModel_HomeDrawsNoEmptyBlockAndSaysSoWhenAllAreEmpty(t *testing.T) {
	t.Parallel()

	list := homeFixture()
	list.Items = nil
	list.WaitingOn = nil
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 80, 24)
	view := plain(m)
	viewHas(t, view, "TO APPROVE  1")
	for _, gone := range []string{"TO DO", "WORKING NOW"} {
		assert.NotContains(t, view, gone)
	}
	m.load(api.WorkListResponse{})
	view = plain(m)
	viewHas(t, view, "Nothing waits on you.")
	for _, gone := range []string{"TO APPROVE", "TO DO", "WORKING NOW", "to approve", "to do"} {
		assert.NotContains(t, view, gone)
	}
}

func TestTUIModel_HomeOpensEachKindAndDownWalksTheBlocksInOrder(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: homeFixture()}, tuiOptions{}, 120, 35)
	for _, tc := range []struct {
		id   string
		keys bool
	}{{"ut-l1.6", true}, {"ut-gp", false}, {"ut-l1.8", false}, {"ut-l1.2", false}, {"ut-l1.5", false}} {
		m.screen = screenNow
		i := slicesIndexWait(m.visWaits(), tc.id)
		settle(m, m.openItem(i, screenNow))
		equal(t, screenItem, m.screen)
		equal(t, tc.id, m.item.wait.id)
		hasA := false
		for _, kv := range m.partKeys() {
			hasA = hasA || kv[0] == "a"
		}
		equal(t, tc.keys, hasA, tc.id)
	}
	m.screen = screenNow
	settle(m, m.openItem(slicesIndexWait(m.visWaits(), "ut-l1.9"), screenNow))
	settle(m, press(m, "down"))
	equal(t, "ut-l1.9", m.item.wait.id, "down scrolls the page and never switches the item")
	press(m, "esc")
	equal(t, screenNow, m.screen)
	equal(t, "ut-l1.9", m.now.id)
}

func TestTUIModel_HomeKeepsTheCursorOnTheSameIDWhenARowIsAddedAbove(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: homeFixture()}, tuiOptions{}, 120, 35)
	press(m, "down")
	press(m, "down")
	equal(t, "ut-l1.9", m.now.id)
	list := homeFixture()
	added := api.WorkItem{ID: "ut-l1.10", Title: "New approval", Type: "task", Status: "open", Parent: "ut-l1", Done: true, Approver: "person:ann", CreatedAt: ago(9 * time.Hour)}
	list.Items = append(list.Items, added)
	list.ToApprove = append(list.ToApprove, added)
	m.load(list)
	equal(t, "ut-l1.9", m.now.id)
	equal(t, 3, m.now.idx)
}

func TestTUIModel_HomeFilterReachesAllThreeBlocks(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: homeFixture()}, tuiOptions{}, 120, 35)
	press(m, "/")
	for _, r := range "ut-l1.3" {
		press(m, string(r))
	}
	equal(t, []string{"ut-l1.3"}, waitIDs(m.visWaits()))
	press(m, "enter")
	press(m, "esc")
	equal(t, 7, len(m.visWaits()))
}

// treeFixture is two goals with tasks, for the Goals tree: ut-ta (ta.1, ta.2) then ut-tb (tb.1).
func treeFixture() api.WorkListResponse {
	task := func(id, parent string) api.WorkItem {
		return api.WorkItem{ID: id, Title: "Task " + id, Type: "task", Status: "open", Parent: parent, CreatedAt: ago(time.Hour)}
	}
	return api.WorkListResponse{Items: []api.WorkItem{
		{ID: "ut-ta", Title: "Goal A", Type: "goal", Status: "open"},
		{ID: "ut-tb", Title: "Goal B", Type: "goal", Status: "open"},
		task("ut-ta.1", "ut-ta"), task("ut-ta.2", "ut-ta"), task("ut-tb.1", "ut-tb"),
	}}
}

func TestTUIModel_GoalsExpandedMatchTheGoldens(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		m := newTestModel(&tuiFake{list: lookFixture()}, tuiOptions{}, w, h)
		press(m, "g")
		press(m, "space")
		view := plain(m)
		checkShape(t, view, w, h)
		golden(t, fmt.Sprintf("tui_goals_open_%dx%d", w, h), view)
	}
}

func TestTUIModel_SpaceExpandsAGoalAndCollapsesItAgain(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: treeFixture()}, tuiOptions{}, 120, 35)
	press(m, "g")
	assert.Equal(t, []string{"ut-ta", "ut-tb"}, m.goalRowIDs())
	assert.NotContains(t, plain(m), "Task ut-ta.1")
	press(m, "space")
	assert.Equal(t, []string{"ut-ta", "ut-ta.1", "ut-ta.2", "ut-tb"}, m.goalRowIDs())
	viewHas(t, plain(m), "▾ Goal A", "Task ut-ta.1", "Task ut-ta.2", "▸ Goal B")
	assert.Equal(t, "ut-ta", m.goals.id)
	press(m, "space")
	assert.Equal(t, []string{"ut-ta", "ut-tb"}, m.goalRowIDs())
	assert.NotContains(t, plain(m), "Task ut-ta.1")
}

func TestTUIModel_SpaceDoesNothingOnATaskRowOrOnHome(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: treeFixture()}, tuiOptions{}, 120, 35)
	press(m, "space")
	assert.Empty(t, m.expanded)
	press(m, "g")
	press(m, "space")
	press(m, "down")
	assert.Equal(t, "ut-ta.1", m.goals.id)
	press(m, "space")
	assert.Equal(t, []string{"ut-ta", "ut-ta.1", "ut-ta.2", "ut-tb"}, m.goalRowIDs())
}

func TestTUIModel_EnterOpensTheGoalPageOnAGoalAndTheItemOnATask(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: treeFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	press(m, "enter")
	assert.Equal(t, screenGoal, m.screen)
	press(m, "esc")
	assert.Equal(t, screenGoals, m.screen)
	assert.Equal(t, "ut-ta", m.goals.id)
	assert.True(t, m.expanded["ut-ta"], "the goal stays expanded after the page")
	press(m, "down")
	settle(m, press(m, "enter"))
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, []string{"ut-ta.1"}, f.shows)
	viewHas(t, plain(m), "Task ut-ta.1")
	press(m, "esc")
	assert.Equal(t, screenGoals, m.screen)
	assert.Equal(t, "ut-ta.1", m.goals.id)
}

func TestTUIModel_TheExpandedSetAndCursorSurviveAPoll(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: treeFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	press(m, "down")
	press(m, "down")
	assert.Equal(t, "ut-ta.2", m.goals.id)
	for range 3 {
		settle(m, press(m, "r"))
	}
	assert.True(t, m.expanded["ut-ta"])
	assert.Equal(t, "ut-ta.2", m.goals.id)
	assert.Equal(t, 2, m.goals.idx)
	viewHas(t, plain(m), "Task ut-ta.1", "› ", "Task ut-ta.2")
}

func TestTUIModel_TheCursorWalksGoalAndTaskRowsInOrderAndRightAndLDoNothing(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: treeFixture()}, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	var seen []string
	for range 4 {
		seen = append(seen, m.goals.id)
		press(m, "down")
	}
	assert.Equal(t, []string{"ut-ta", "ut-ta.1", "ut-ta.2", "ut-tb"}, seen)
	assert.Equal(t, "ut-tb", m.goals.id, "down stops at the last row")
	press(m, "up")
	assert.Equal(t, "ut-ta.2", m.goals.id)
	before := plain(m)
	press(m, "right")
	press(m, "l")
	assert.Equal(t, screenGoals, m.screen)
	assert.Equal(t, before, plain(m))
	assert.Equal(t, []string{"ut-ta", "ut-ta.1", "ut-ta.2", "ut-tb"}, m.goalRowIDs())
}

func TestGoalsItemNeverWalks(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: treeFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space") // Goal A: rows A, a.1, a.2, then B
	press(m, "down")
	press(m, "down")
	press(m, "down") // Goal B
	press(m, "space")
	assert.Equal(t, []string{"ut-ta", "ut-ta.1", "ut-ta.2", "ut-tb", "ut-tb.1"}, m.goalRowIDs())
	press(m, "up") // ut-ta.2, with the goal row B between it and ut-tb.1
	settle(m, press(m, "enter"))
	assert.Equal(t, "ut-ta.2", m.item.wait.id)

	for _, k := range []string{"down", "j", "up", "k"} {
		settle(m, press(m, k))
		assert.Equal(t, "ut-ta.2", m.item.wait.id, "%s never switches to another item", k)
	}
	assert.Equal(t, []string{"ut-ta.2"}, f.shows, "no other item is read")

	press(m, "esc")
	assert.Equal(t, screenGoals, m.screen)
	assert.Equal(t, "ut-ta.2", m.goals.id, "esc lands on the row the Item was opened from")
}

func TestGoalsFilterSkipsCollapsedTasks(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: treeFixture()}, tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space") // only Goal A is open
	press(m, "/")
	typeText(m, "ut-ta.2")
	view := plain(m)
	viewHas(t, view, "GOALS  1", "Goal A", "Task ut-ta.2")
	assert.NotContains(t, view, "Task ut-ta.1")
	press(m, "esc")
	press(m, "/")
	typeText(m, "ut-tb.1")
	view = plain(m)
	viewHas(t, view, "GOALS  0", "No match.")
	assert.NotContains(t, view, "Task ut-tb.1")
	assert.False(t, m.expanded["ut-tb"], "the filter does not expand a collapsed goal")
}

// goalDocsModel is the Goal page of ut-d (notes with a URL, two tasks) with its artifacts read from docs.
func goalDocsModel(t *testing.T, docs *[]api.Artifact, artErr *error, w, h int) (*tuiModel, *tuiFake) {
	t.Helper()
	task := func(id string, tags ...string) api.WorkItem {
		return api.WorkItem{ID: id, Title: "Task " + id, Type: "task", Status: "open", Parent: "ut-d", Tags: tags, CreatedAt: ago(time.Hour)}
	}
	f := &tuiFake{list: api.WorkListResponse{Items: []api.WorkItem{
		{ID: "ut-d", Title: "Docs goal", Type: "goal", Status: "open", Notes: "Plan: https://example.com/plan"},
		task("ut-d.1"), task("ut-d.2", "owner"),
	}}}
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: f.list.Items[0].Notes}}, nil
	}
	src := f.source()
	src.artifacts = func(_ context.Context, id string) ([]api.Artifact, error) {
		if artErr != nil && *artErr != nil {
			return nil, *artErr
		}
		var out []api.Artifact
		for _, a := range *docs {
			if a.Item == id {
				out = append(out, a)
			}
		}
		return out, nil
	}
	src.readArtifact = func(context.Context, api.Artifact) ([]byte, error) { return []byte("# Spec\n\nthe body"), nil }
	m := newTestModel(f, tuiOptions{}, w, h)
	m.src = src
	press(m, "g")
	settle(m, press(m, "enter"))
	require.Equal(t, screenGoal, m.screen)
	return m, f
}

func goalDoc() api.Artifact {
	return api.Artifact{Item: "ut-d", Name: "spec.md", Version: 1, ContentType: "text/markdown", Size: 20, By: "writer"}
}

func TestTUIModel_TheGoalPageListsDocsAndADigitOpensOneAndEscReturnsToThePage(t *testing.T) {
	t.Parallel()

	docs := []api.Artifact{goalDoc()}
	m, _ := goalDocsModel(t, &docs, nil, 120, 35)
	viewHas(t, plain(m), "ATTACHMENTS", "1 ▤ spec.md", "Task ut-d.1")
	assert.NotContains(t, plain(m), "▤ https://example.com/plan", "a link in a note stays in the note")
	assert.NotContains(t, plain(m), "spec.md@1", "a file shows by name, no version")
	assert.NotContains(t, plain(m), "bytes")
	settle(m, press(m, "1"))
	require.Equal(t, screenDoc, m.screen)
	viewHas(t, plain(m), "Docs goal › spec.md")
	assert.NotContains(t, plain(m), "by writer")
	settle(m, press(m, "esc"))
	require.Equal(t, screenGoal, m.screen, "back on the Goal page, not Home or an Item")
	viewHas(t, plain(m), "ATTACHMENTS", "1 ▤ spec.md")
}

func TestTUIModel_TheGoalPageHasNoDocsLineWithoutDocs(t *testing.T) {
	t.Parallel()

	m, f := goalDocsModel(t, &[]api.Artifact{}, nil, 120, 35)
	f.list.Items[0].Notes = "no links"
	settle(m, press(m, "r"))
	assert.NotContains(t, plain(m), "ATTACHMENTS")
	viewHas(t, plain(m), "Task ut-d.1")
}

func TestTUIModel_TheGoalPageTaskRowsAreTheGoalsTreeRows(t *testing.T) {
	t.Parallel()

	docs := []api.Artifact{goalDoc()}
	m, _ := goalDocsModel(t, &docs, nil, 120, 35)
	rows := func() []string {
		var out []string
		for _, l := range strings.Split(plain(m), "\n") {
			if strings.Contains(l, "Task ut-d.") {
				out = append(out, strings.Join(strings.Fields(strings.TrimLeft(l, " ›*")), " "))
			}
		}
		return out
	}
	page := rows()
	require.Len(t, page, 2)
	press(m, "esc")
	press(m, "space")
	assert.Equal(t, page, rows())
}

func TestTUIModel_AFailingArtifactListIsOneLineAndTheTasksStillShow(t *testing.T) {
	t.Parallel()

	docs := []api.Artifact{}
	artErr := error(errors.New("boom"))
	m, _ := goalDocsModel(t, &docs, &artErr, 120, 35)
	view := plain(m)
	assert.Equal(t, 1, strings.Count(view, "could not list the artifacts"))
	viewHas(t, view, "Task ut-d.1", "Task ut-d.2")
}

func TestTUIModel_APollThatAddsAnArtifactShowsItOnTheOpenGoalPage(t *testing.T) {
	t.Parallel()

	docs := []api.Artifact{}
	m, _ := goalDocsModel(t, &docs, nil, 120, 35)
	assert.NotContains(t, plain(m), "spec.md")
	docs = append(docs, goalDoc())
	settle(m, m.tick(tuiTickMsg{gen: m.tickGen}))
	viewHas(t, plain(m), "1 ▤ spec.md")
}

func TestTUIModel_ShowRepliesForTheOtherPageAreDropped(t *testing.T) {
	t.Parallel()

	docs := []api.Artifact{goalDoc()}
	m, _ := goalDocsModel(t, &docs, nil, 120, 35)
	m.Update(tuiShowMsg{gen: m.showGen, id: "ut-d.1", resp: api.WorkShowResponse{Item: api.WorkItem{Notes: "item notes https://example.com/item"}}})
	assert.NotContains(t, plain(m), "item notes")
	assert.NotContains(t, plain(m), "https://example.com/item")

	late := tuiShowMsg{gen: m.showGen, id: "ut-d", resp: api.WorkShowResponse{Item: api.WorkItem{Notes: "late goal https://example.com/late"}}}
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	before := m.item.notes
	m.Update(late)
	assert.Equal(t, before, m.item.notes)
	assert.Equal(t, "ut-d.1", m.item.wait.id)
}

func TestTUIModel_GoalPageWithAndWithoutDocsMatchTheGoldens(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		docs := []api.Artifact{goalDoc()}
		m, f := goalDocsModel(t, &docs, nil, w, h)
		with := plain(m)
		checkShape(t, with, w, h)
		golden(t, fmt.Sprintf("tui_goal_docs_%dx%d", w, h), with)
		docs = nil
		f.list.Items[0].Notes = ""
		settle(m, press(m, "r"))
		without := plain(m)
		checkShape(t, without, w, h)
		golden(t, fmt.Sprintf("tui_goal_nodocs_%dx%d", w, h), without)
	}
}
