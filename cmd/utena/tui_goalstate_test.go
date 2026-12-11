package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func goalRowText(view, title string) string {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, title) {
			return strings.Join(strings.Fields(l), " ")
		}
	}
	return ""
}

func TestTUIGoals_EachRowNamesItsStateInWords(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		for _, noColor := range []bool{false, true} {
			m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{noColor: noColor}, size[0], size[1])
			press(m, "g")
			view := plain(m)
			for title, state := range map[string]string{
				"Shared server storage": "waiting on you",
				"Dashboard":             "working",
				"Mobile client":         "ready",
			} {
				assert.Contains(t, goalRowText(view, title), state, "%v noColor=%v %s", size, noColor, title)
			}
			assert.Contains(t, goalRowText(view, "Retry queue"), "blocked")
		}
	}
}

func goalDoneList() api.WorkListResponse {
	goal := func(id, title string) api.WorkItem {
		return api.WorkItem{ID: id, Title: title, Type: "goal", Status: "open", Projects: []string{"demo"}, CreatedAt: ago(48 * 3600e9)}
	}
	task := func(id, parent, status string) api.WorkItem {
		return api.WorkItem{ID: id, Title: "Task " + id, Type: "task", Status: status, Parent: parent, Projects: []string{"demo"}}
	}
	return api.WorkListResponse{
		// The default list carries no closed item: g-mixed has its one open task, g-none and g-done have none.
		Items:       []api.WorkItem{goal("g-none", "No tasks goal"), goal("g-done", "Finished goal"), goal("g-mixed", "Mixed goal"), task("g-mixed.2", "g-mixed", "open")},
		ClosedTasks: []api.WorkItem{task("g-done.1", "g-done", "closed"), task("g-done.2", "g-done", "closed")},
	}
}

func TestTUIGoals_AllTasksClosedSaysAllDoneAndNoTasksStaysForNone(t *testing.T) {
	t.Parallel()

	data := deriveTuiData(goalDoneList())
	states := map[string]string{}
	for _, g := range data.goals {
		states[g.item.ID] = g.state
	}
	assert.Equal(t, map[string]string{"g-none": goalNoTasks, "g-done": goalAllDone, "g-mixed": goalReady}, states)
}

func TestTUIGoals_AllDoneShowsAsAWordAtEveryWidthAndWithoutColour(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		for _, noColor := range []bool{false, true} {
			m := newTestModel(&tuiFake{list: goalDoneList()}, tuiOptions{noColor: noColor}, size[0], size[1])
			press(m, "g")
			view := plain(m)
			assert.Contains(t, goalRowText(view, "Finished goal"), "all done", "%v noColor=%v", size, noColor)
			assert.Contains(t, goalRowText(view, "No tasks goal"), "no tasks")
			assert.NotContains(t, goalRowText(view, "Finished goal"), "no tasks")
			assert.NotContains(t, goalRowText(view, "Mixed goal"), "all done")
		}
	}
}

func TestTUIGoals_ClosedTasksAreReadOnlyWhenAGoalHasNoOpenTask(t *testing.T) {
	t.Parallel()

	var all int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := api.WorkListResponse{Items: []api.WorkItem{{ID: "g-1", Type: "goal", Status: "open"}}}
		if r.URL.Query().Get("all") != "" {
			all++
			resp.Items = []api.WorkItem{
				{ID: "g-1.1", Type: "task", Status: "closed", Parent: "g-1"},
				{ID: "g-9.1", Type: "task", Status: "closed", Parent: "g-9"},
				{ID: "g-1.2", Type: "task", Status: "open", Parent: "g-1"},
			}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	client := api.NewClient(srv.URL, srv.Client(), time.Second, time.Second)

	list, err := tuiListWork(client)(context.Background(), api.WorkQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 1, all, "one more call, because g-1 lists no task")
	if assert.Len(t, list.ClosedTasks, 1) {
		assert.Equal(t, "g-1.1", list.ClosedTasks[0].ID, "only a closed task of a goal with no open task")
	}
}

func TestTUIGoals_NoExtraCallWhenEveryGoalHasAnOpenTask(t *testing.T) {
	t.Parallel()

	var all int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("all") != "" {
			all++
		}
		_ = json.NewEncoder(w).Encode(api.WorkListResponse{Items: []api.WorkItem{
			{ID: "g-1", Type: "goal", Status: "open"}, {ID: "g-1.1", Type: "task", Status: "open", Parent: "g-1"},
		}})
	}))
	t.Cleanup(srv.Close)
	client := api.NewClient(srv.URL, srv.Client(), time.Second, time.Second)

	list, err := tuiListWork(client)(context.Background(), api.WorkQuery{})
	assert.NoError(t, err)
	assert.Zero(t, all)
	assert.Empty(t, list.ClosedTasks)
}
