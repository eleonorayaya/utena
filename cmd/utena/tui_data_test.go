package main

import (
	"slices"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestDeriveTuiData_WaitsAreOrderedAndPairedWithTheirGoal(t *testing.T) {
	t.Parallel()

	data := deriveTuiData(tuiFixture())
	var ids, kinds []string
	for _, w := range data.waits {
		ids = append(ids, w.id)
		kinds = append(kinds, w.kind)
	}
	equal(t, []string{"ut-p3.1", "ut-p2.1", "ut-p1.1"}, ids)
	equal(t, []string{"approval", "approval", "approval"}, kinds)
	first := data.waits[0]
	equal(t, "ut-p3.1", first.task.ID)
	equal(t, "Login discovery", first.goal.Title)
	equal(t, "demo", first.project)
	equal(t, "docs/login-plan.md", first.link)
	var work []string
	for _, w := range data.working {
		work = append(work, w.kind+":"+w.id)
	}
	equal(t, []string{"task:ut-p5.1", "task:ut-p6.1", "task:ut-p7.1"}, work)
	// A paused task is its own section, never in Working now.
	equal(t, 1, len(data.paused))
	last := data.paused[0]
	equal(t, "paused:ut-p4.1", last.kind+":"+last.id)
	equal(t, "Retry queue for outbound mail", last.goal.Title)
	equal(t, "ut-p4.1", last.task.ID)
}

func TestDeriveTuiData_GoalStatesFollowTheirTasks(t *testing.T) {
	t.Parallel()

	data := deriveTuiData(tuiFixture())
	var got []string
	for _, g := range data.goals {
		got = append(got, g.item.Title+": "+g.state)
	}
	equal(t, []string{
		"Shared server storage: waiting on you",
		"Sign-off flow: waiting on you",
		"Login discovery: waiting on you",
		"Retry queue for outbound mail: blocked",
		"Dashboard: working",
		"Nightly export job: working",
		"Settings page redesign: working",
		"Mobile client: ready",
	}, got)
}

func TestDeriveTuiData_KindsFromGatesAndTags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		list api.WorkListResponse
		want []string
	}{
		{"a plain wait is an outside wait", api.WorkListResponse{
			Items:     []api.WorkItem{{ID: "ut-a.1", Title: "T", Type: "task", Status: "open", Parent: "ut-a", After: []string{"ut-g"}}, {ID: "ut-a", Title: "G", Type: "goal", Status: "open"}},
			WaitingOn: []api.WorkItem{{ID: "ut-g", Title: "Keep the limit?", Type: "gate", AwaitType: "human"}},
		}, []string{"outside:ut-g"}},
		{"a task tagged owner needs you", api.WorkListResponse{
			Items: []api.WorkItem{{ID: "ut-a.1", Title: "T", Type: "task", Status: "open", Tags: []string{"owner"}}},
		}, []string{"needs you:ut-a.1"}},
		{"paused wins over owner and a closed task is left out", api.WorkListResponse{
			Items: []api.WorkItem{
				{ID: "ut-a.1", Title: "T", Type: "task", Status: "open", Tags: []string{"owner"}, After: []string{"ut-p"}},
				{ID: "ut-a.2", Title: "U", Type: "task", Status: "closed", After: []string{"ut-p"}},
			},
			WaitingOn: []api.WorkItem{{ID: "ut-p", Title: "Waiting for a decision", Type: "gate", Status: "open", AwaitType: api.AwaitPause}},
		}, []string{"paused:ut-a.1"}},
		{"a task tagged blocked is only a task", api.WorkListResponse{
			Items: []api.WorkItem{{ID: "ut-a.1", Title: "T", Type: "task", Status: "open", Tags: []string{"blocked"}}},
		}, nil},
		{"an open task that is waited on is not a wait", api.WorkListResponse{
			Items:     []api.WorkItem{{ID: "ut-a.2", Title: "U", Type: "task", Status: "open", After: []string{"ut-a.1"}}},
			WaitingOn: []api.WorkItem{{ID: "ut-a.1", Title: "T", Type: "task", Status: "open"}},
		}, nil},
		{"a gate nothing listed waits on still shows, outside", api.WorkListResponse{
			WaitingOn: []api.WorkItem{{ID: "ut-g", Title: "Keep it?", Type: "gate", AwaitType: "human", Tags: []string{"sign-off"}}},
		}, []string{"outside:ut-g"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got []string
			data := deriveTuiData(tt.list)
			for _, w := range slices.Concat(data.waits, data.working, data.outside, data.paused) {
				got = append(got, w.kind+":"+w.id)
			}
			equal(t, tt.want, got)
		})
	}
}

func TestWaitSince_LabelsByKindAndFallsBackToSeen(t *testing.T) {
	t.Parallel()

	at := func(d time.Duration) *time.Time { return ago(d) }
	tests := []struct {
		name string
		w    tuiWait
		want string
	}{
		{"an approval is waiting", tuiWait{kind: kindApproval, created: at(2 * time.Hour)}, "waiting 2 h"},
		{"a wait in minutes", tuiWait{kind: kindOutside, created: at(12 * time.Minute)}, "waiting 12 m"},
		{"a paused task is only open", tuiWait{kind: kindPaused, created: at(12 * time.Minute)}, "open 12 m"},
		{"a task that asks is open", tuiWait{kind: kindAsk, created: at(72 * time.Hour)}, "open 3 d"},
		{"a time ahead of the clock is just now", tuiWait{kind: kindOutside, created: at(-time.Hour)}, "waiting just now"},
		{"no time is the time it was first seen", tuiWait{kind: kindApproval, seen: tuiClockAt.Add(-time.Hour)}, "seen 13:33"},
		{"a plain task is open", tuiWait{kind: kindTask, created: at(3 * time.Hour)}, "open 3 h"},
	}
	for _, tt := range tests {
		equal(t, tt.want, waitSince(tt.w, tuiClockAt), tt.name)
	}
}
