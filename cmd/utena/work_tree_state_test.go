package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func stateOf(t *testing.T, id string, items ...api.WorkItem) string {
	t.Helper()
	for _, r := range buildWorkTree(api.WorkListResponse{Items: items, WaitingOn: []api.WorkItem{treeItem("ut-w", "Gate", "gate", "open", "", "")}}).rows() {
		if r.item.ID == id {
			return r.state
		}
	}
	t.Fatalf("%s not in the tree", id)
	return ""
}

func TestBuildWorkTree_AGoalHasARealState(t *testing.T) {
	t.Parallel()
	goal := func(status, assignee string, after ...string) api.WorkItem {
		return treeItem("g", "G", "goal", status, assignee, "", after...)
	}
	task := func(id, status, assignee string, after ...string) api.WorkItem {
		return treeItem("g."+id, "T"+id, "task", status, assignee, "g", after...)
	}
	tests := map[string]struct {
		items []api.WorkItem
		want  string
	}{
		"no tasks":                      {[]api.WorkItem{goal("open", "")}, "empty"},
		"all tasks closed":              {[]api.WorkItem{goal("open", ""), task("1", "closed", "")}, "empty"},
		"one active task":               {[]api.WorkItem{goal("open", ""), task("1", "in_progress", "ws.a"), task("2", "open", "")}, "active"},
		"only ready tasks":              {[]api.WorkItem{goal("open", ""), task("1", "open", "")}, "ready"},
		"ready and waiting":             {[]api.WorkItem{goal("open", ""), task("1", "open", "", "ut-w"), task("2", "open", "")}, "ready"},
		"all waiting":                   {[]api.WorkItem{goal("open", ""), task("1", "open", "", "ut-w")}, "waiting"},
		"own wait over ready tasks":     {[]api.WorkItem{goal("open", "", "ut-w"), task("1", "open", "")}, "waiting"},
		"held by an agent":              {[]api.WorkItem{goal("open", "ws.a")}, "active"},
		"only a task awaiting approval": {[]api.WorkItem{goal("open", ""), doneTask("1")}, "active"},
		"closed":                        {[]api.WorkItem{goal("closed", ""), task("1", "open", "")}, "done"},
		"closed with a closed await":    {[]api.WorkItem{goal("closed", "", "ut-w")}, "done"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, stateOf(t, "g", tt.items...))
		})
	}
}

func TestBuildWorkTree_ATaskUnderAWaitingGoalIsWaiting(t *testing.T) {
	t.Parallel()
	items := []api.WorkItem{treeItem("g", "G", "goal", "open", "", "", "ut-w"), treeItem("g.1", "T", "task", "open", "", "g"), treeItem("g.2", "H", "task", "in_progress", "ws.a", "g")}

	assert.Equal(t, "waiting", stateOf(t, "g.1", items...))
	assert.Equal(t, "active", stateOf(t, "g.2", items...))
}

func TestShowState_ComesFromTheItemItsTasksAndWaitingOn(t *testing.T) {
	t.Parallel()
	gate := treeItem("ut-w", "Gate", "gate", "open", "", "")
	goal := treeItem("g", "G", "goal", "open", "", "")
	done := treeItem("g.1", "A", "task", "closed", "", "g")
	next := treeItem("g.2", "B", "task", "open", "", "g", "g.1")
	waits := treeItem("g.3", "C", "task", "open", "", "g", "ut-w")

	assert.Equal(t, "empty", showState(api.WorkShowResponse{Item: goal}))
	assert.Equal(t, "ready", showState(api.WorkShowResponse{Item: goal, Tasks: []api.WorkItem{done, next, waits}}))
	assert.Equal(t, "waiting", showState(api.WorkShowResponse{Item: goal, Tasks: []api.WorkItem{waits}}))
	assert.Equal(t, "waiting", showState(api.WorkShowResponse{Item: treeItem("g", "G", "goal", "open", "", "", "ut-w"), WaitingOn: []api.WorkItem{gate}, Tasks: []api.WorkItem{done}}))
	assert.Equal(t, "waiting", showState(api.WorkShowResponse{Item: waits, WaitingOn: []api.WorkItem{gate}}))
	assert.Equal(t, "ready", showState(api.WorkShowResponse{Item: next}))
	assert.Equal(t, "done", showState(api.WorkShowResponse{Item: done}))
}

func doneTask(id string) api.WorkItem {
	it := treeItem("g."+id, "T"+id, "task", "in_progress", "ws.a", "g")
	it.Done = true
	return it
}

func TestBuildWorkTree_ATaskMarkedDoneIsInApprovalAheadOfActive(t *testing.T) {
	t.Parallel()
	items := []api.WorkItem{treeItem("g", "G", "goal", "open", "", ""), doneTask("1"), treeItem("g.2", "H", "task", "in_progress", "ws.a", "g")}

	assert.Equal(t, "approval", stateOf(t, "g.1", items...))
	assert.Equal(t, "active", stateOf(t, "g.2", items...))
}
