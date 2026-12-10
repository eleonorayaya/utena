package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

// crumbLineOf is the line under the tabs.
func crumbLineOf(m *tuiModel) string {
	return strings.TrimSpace(strings.Split(plain(m), "\n")[1])
}

func TestTUICrumbs_TheItemIsLocatedByProjectGoalAndItemWhateverTheRoute(t *testing.T) {
	t.Parallel()

	const id = "ut-l1.2"
	want := "demo › Look goal › Task ut-l1.2"
	newModel := func() *tuiModel { return newTestModel(&tuiFake{list: lookFixture()}, tuiOptions{}, 120, 35) }

	home := newModel()
	i := slicesIndexWait(home.visWaits(), id)
	require.GreaterOrEqual(t, i, 0, "the task is on Home")
	settle(home, home.openItem(i, screenNow))
	require.Equal(t, screenItem, home.screen)
	require.Equal(t, id, home.item.wait.id)
	assert.Equal(t, want, crumbLineOf(home), "from Home")

	goals := newModel()
	goals.expanded["ut-l1"] = true
	i = slicesIndexWait(goals.goalTaskWaits(), id)
	require.GreaterOrEqual(t, i, 0, "the task is on Goals")
	settle(goals, goals.openItem(i, screenGoals))
	require.Equal(t, id, goals.item.wait.id)
	assert.Equal(t, want, crumbLineOf(goals), "from Goals")

	goal := newModel()
	g, ok := goal.goalByID("ut-l1")
	require.True(t, ok)
	settle(goal, goal.enterGoal(g, false))
	var ids []string
	for _, tk := range goal.visTasks() {
		ids = append(ids, tk.item.ID)
	}
	i = slices.Index(ids, id)
	require.GreaterOrEqual(t, i, 0, "the task is on the Goal page")
	settle(goal, goal.openItem(i, screenGoal))
	require.Equal(t, id, goal.item.wait.id)
	assert.Equal(t, want, crumbLineOf(goal), "from the Goal page")

	// A subtask adds its parent.
	m := newTestModel(bugFake(), tuiOptions{}, 120, 35)
	press(m, "g")
	press(m, "space")
	press(m, "down")
	press(m, "space")
	press(m, "down")
	settle(m, press(m, "enter"))
	require.Equal(t, "ut-b.1.5", m.item.wait.id)
	assert.Equal(t, "demo › Bug goal › Design the pages › Throwaway task", crumbLineOf(m))
	assert.NotContains(t, plain(m), "Goals › Item")
}

func TestTUICrumbs_GoalAndHomeAndGoalsCarryTheRightLines(t *testing.T) {
	t.Parallel()

	m := newTestModel(bugFake(), tuiOptions{}, 120, 35)
	home := strings.Split(plain(m), "\n")
	assert.NotContains(t, home[1], "›", "Home has no breadcrumb line")
	press(m, "g")
	assert.NotContains(t, strings.Split(plain(m), "\n")[1], "›", "Goals has no breadcrumb line")
	settle(m, press(m, "enter"))
	require.Equal(t, screenGoal, m.screen)
	assert.Equal(t, "demo › Bug goal", crumbLineOf(m))
	assert.NotContains(t, plain(m), "Goals › Goal")
}

func TestTUICrumbs_ALongTitleIsCutInTheMiddleAndTheLastSegmentIsNeverCut(t *testing.T) {
	t.Parallel()

	segs := tuiCutCrumbs([]string{"demo", "A very long goal title that goes on and on and on", "The item title stays whole always"}, 50)
	require.Len(t, segs, 3)
	assert.Equal(t, "The item title stays whole always", segs[2])
	assert.Contains(t, segs[1], "…")
	assert.Equal(t, "demo", segs[0])
	assert.LessOrEqual(t, len([]rune(strings.Join(segs, tuiCrumbSep)))+2, 50)
}

func TestTUICrumbs_EscGoesBackOneStepAlongTheRouteTaken(t *testing.T) {
	t.Parallel()

	m := newTestModel(bugFake(), tuiOptions{}, 120, 35)
	press(m, "g")
	settle(m, press(m, "enter")) // Goal page
	press(m, "down")
	settle(m, press(m, "enter")) // Item from the Goal page
	require.Equal(t, screenItem, m.screen)
	settle(m, press(m, "o")) // the goal again
	require.Equal(t, screenGoal, m.screen)
	assert.Equal(t, "demo › Bug goal", crumbLineOf(m))
	settle(m, press(m, "esc"))
	assert.Equal(t, screenItem, m.screen, "esc from o returns to the Item")
	settle(m, press(m, "esc"))
	assert.Equal(t, screenGoal, m.screen, "then to the Goal page it came from")
	settle(m, press(m, "esc"))
	assert.Equal(t, screenGoals, m.screen)
}

func TestTUICrumbs_ADocEndsTheLocationWithItsFileName(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 140, 24)
	line := crumbLineOf(m)
	assert.True(t, strings.HasPrefix(line, "demo › Login discovery › "), line)
	assert.Contains(t, line, "› login-plan.md")
	assert.Regexp(t, `\d+-\d+ of \d+$`, strings.TrimRight(line, " "), "the range is at the right")
	assert.NotContains(t, plain(m), "Home › Item")
}

func TestTUIItem_DownAndJScrollThePageAndNeverSwitchTheItem(t *testing.T) {
	t.Parallel()

	list := tuiFixture()
	f := &tuiFake{list: list}
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		resp := api.WorkShowResponse{}
		for _, it := range f.list.Items {
			if it.ID == id {
				resp.Item = it
				resp.Item.Notes = strings.Repeat("a note line\n", 40)
			}
		}
		return resp, nil
	}
	m := newTestModel(f, tuiOptions{}, 80, 24)
	settle(m, press(m, "enter"))
	id := m.item.wait.id
	assert.Zero(t, m.scroll)
	for _, k := range []string{"j", "down", "j"} {
		settle(m, press(m, k))
	}
	assert.Equal(t, id, m.item.wait.id)
	assert.Equal(t, 3, m.scroll, "three lines down")
	settle(m, press(m, "k"))
	assert.Equal(t, 2, m.scroll)
	assert.NotContains(t, plain(m), "↑↓ next")
	assert.Contains(t, plain(m), "↑↓ scroll")
}

func TestTUIItem_TheAskShowsEveryNoteInFull(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		resp := api.WorkShowResponse{}
		for _, it := range f.list.Items {
			if it.ID == id {
				resp.Item = it
				var notes []string
				for i := 1; i <= 15; i++ {
					notes = append(notes, "note number "+strings.Repeat("x", i))
				}
				resp.Item.Notes = strings.Join(notes, "\n")
			}
		}
		return resp, nil
	}
	m := newTestModel(f, tuiOptions{}, 120, 80)
	settle(m, press(m, "enter"))
	view := plain(m)
	viewHas(t, view, "ASK", "note number x", "15. note number "+strings.Repeat("x", 15))
	assert.NotContains(t, view, "  …")
}

func TestTUIItem_KeysFollowMyPart(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		id   string
		want []string
		not  []string
	}{
		{"ut-l1.6", []string{"a approve", "c send back", "p pause"}, []string{"d done"}},
		{"ut-l1.8", []string{"d done", "p pause"}, []string{"a approve", "c send back"}},
		{"ut-l1.2", []string{"p pause"}, []string{"a approve", "d done"}},
	} {
		m := newTestModel(&tuiFake{list: lookFixture()}, tuiOptions{}, 120, 35)
		settle(m, m.openItem(slicesIndexWait(m.visWaits(), tc.id), screenNow))
		require.Equal(t, tc.id, m.item.wait.id)
		keys := m.partKeysText()
		for _, w := range tc.want {
			assert.Contains(t, keys, w, tc.id)
		}
		for _, w := range tc.not {
			assert.NotContains(t, keys, w, tc.id)
		}
	}
}

func TestTUIItem_DMarksAToDoDoneAndPPausesWithAReason(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: lookFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, m.openItem(slicesIndexWait(m.visWaits(), "ut-l1.8"), screenNow))
	press(m, "a")
	assert.Equal(t, ansKeys, m.item.ans.mode, "a does nothing on a to do")
	toConfirm(m, "d", "")
	press(m, "enter")
	require.Equal(t, ansConfirm, m.item.ans.mode)
	viewHas(t, plain(m), "utena work done ut-l1.8")
	drive(m, press(m, "y"))
	assert.Equal(t, [][3]string{{"ut-l1.8", "done", ""}}, f.answers)

	f2 := &tuiFake{list: lookFixture()}
	m2 := newTestModel(f2, tuiOptions{}, 120, 35)
	settle(m2, m2.openItem(slicesIndexWait(m2.visWaits(), "ut-l1.2"), screenNow))
	toConfirm(m2, "p", "waiting for the vendor")
	require.Equal(t, ansConfirm, m2.item.ans.mode)
	viewHas(t, plain(m2), "utena work pause ut-l1.2 'waiting for the vendor'")
	drive(m2, press(m2, "y"))
	assert.Equal(t, [][3]string{{"ut-l1.2", "pause", "waiting for the vendor"}}, f2.answers)
}

func TestTUICrumbs_AFileAttachedToTheGoalHangsUnderTheGoalAndOneOnTheItemUnderTheItem(t *testing.T) {
	t.Parallel()
	build := func(gate, goal string) []api.Artifact {
		return []api.Artifact{
			{Item: gate, Name: "plan.md", Version: 1, ContentType: "text/markdown", Size: 10},
			{Item: goal, Name: "goal-notes.md", Version: 1, ContentType: "text/markdown", Size: 10},
		}
	}
	m, _ := artifactModel(t, build, map[string]string{"plan.md@1": "# plan", "goal-notes.md@1": "# notes"})
	itemTrail := strings.Join(m.itemTrail(), tuiCrumbSep)
	settle(m, press(m, "1"))
	require.Equal(t, screenDoc, m.screen)
	assert.Equal(t, strings.Join(m.crumbs(), tuiCrumbSep), itemTrail+tuiCrumbSep+"plan.md")
	settle(m, press(m, "esc"))
	settle(m, press(m, "2"))
	require.Equal(t, screenDoc, m.screen)
	got := m.crumbs()
	require.GreaterOrEqual(t, len(got), 2)
	assert.Equal(t, "goal-notes.md", got[len(got)-1])
	assert.Equal(t, m.item.wait.goal.Title, got[len(got)-2], "project › goal › file: the item is not in it")
	assert.NotContains(t, got, m.item.wait.title)
}
