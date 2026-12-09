package main

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestBuildWorkTree_GroupsTasksUnderTheirGoalInAfterOrder(t *testing.T) {
	t.Parallel()

	list := api.WorkListResponse{Items: []api.WorkItem{
		{ID: "ut-a.2", Title: "Second", Type: "task", Status: "open", Parent: "ut-a", After: []string{"ut-a.1"}},
		{ID: "ut-a", Title: "Goal A", Type: "goal", Status: "open"},
		{ID: "ut-a.1", Title: "First", Type: "task", Status: "in_progress", Parent: "ut-a", After: []string{"ut-pz"}},
		{ID: "ut-z.1", Title: "Loose", Type: "task", Status: "open", Parent: "ut-z"},
	}, WaitingOn: []api.WorkItem{{ID: "ut-pz", Title: "Waiting for a decision", Type: "gate", Status: "open", AwaitType: api.AwaitPause}}}
	tree := buildWorkTree(list)
	equal(t, 1, len(tree.goals))
	equal(t, "ut-a", tree.goals[0].goal.item.ID)
	equal(t, "active", tree.goals[0].goal.state)
	equal(t, false, tree.goals[0].goal.task)
	equal(t, 2, len(tree.goals[0].tasks))
	first, second := tree.goals[0].tasks[0], tree.goals[0].tasks[1]
	equal(t, "ut-a.1", first.item.ID)
	equal(t, "active", first.state)
	equal(t, true, first.blocked)
	equal(t, true, first.task)
	equal(t, "ut-a.2", second.item.ID)
	equal(t, "waiting", second.state)
	equal(t, false, second.blocked)
	equal(t, []string{"First (ut-a.1)"}, second.waits)
	equal(t, 1, len(tree.detached))
	equal(t, "ut-z.1", tree.detached[0].item.ID)
	equal(t, false, tree.detached[0].task)
	equal(t, 4, len(tree.rows()))
}

func TestBuildWorkTree_EmptyListHasNoRows(t *testing.T) {
	t.Parallel()

	equal(t, 0, len(buildWorkTree(api.WorkListResponse{}).rows()))
}
