package work_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// listed is the store after it learnt that the caller is me and applied the list.
func listed(me string, l api.WorkListResponse) work.Store {
	s, _ := work.New(nil).Update(work.Identified{Principal: me})
	s, _ = s.Update(work.Listed{List: l})
	return s
}

func workList() api.WorkListResponse {
	return api.WorkListResponse{Items: []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open"},
		{ID: "g4", Type: "goal", Status: "open", TasksClosed: true},
		{ID: "g5", Type: "goal", Status: "closed", TasksClosed: true},
		{ID: "a1", Type: "task", Status: "in_progress", Done: true, Approver: "owner"},
		{ID: "a2", Type: "task", Status: "closed", Done: true, Approver: "owner"},
		{ID: "a3", Type: "task", Status: "in_progress", Done: true, Approver: "ws.agent"},
		{ID: "a4", Type: "task", Status: "in_progress", Approver: "owner"},
		{ID: "a5", Type: "goal", Status: "open", Done: true, Approver: "owner"},
	}}
}

func TestNeedYouCountsTasksAwaitingMyApprovalAndOpenGoalsWithAllTasksClosed(t *testing.T) {
	assert.Equal(t, 0, work.NeedYou(work.Store{}))
	assert.Equal(t, 2, work.NeedYou(listed("owner", workList())), "a1, and the goal g4")
}

func TestAwaitingMyApprovalIsDoneNotClosedAndMine(t *testing.T) {
	var ids []string
	for _, it := range work.AwaitingMyApproval(listed("owner", workList())) {
		ids = append(ids, it.ID)
	}
	assert.Equal(t, []string{"a1"}, ids, "not a2 (closed), a3 (another approver), a4 (not marked done) or a5 (a goal)")
}

func TestDoneReasonIsTheLastDoneNoteUnlessItWasSentBackAfter(t *testing.T) {
	for name, c := range map[string]struct{ notes, want string }{
		"done":                  {"Lead: hi\nDone by a.b: PR 1", "Done by a.b: PR 1"},
		"done, sent back, done": {"Done by a.b: PR 1\nSent back by me: no\nDone by a.b: PR 2", "Done by a.b: PR 2"},
		"sent back after":       {"Done by a.b: PR 1\nSent back by me: no", ""},
		"the same reason twice": {"Done by a.b: PR 1\nSent back by me: no\nDone by a.b: PR 1", "Done by a.b: PR 1"},
		"no reason given":       {"Lead: hi", ""},
		"a later lead note":     {"Done by a.b: PR 1\nLead: please hurry", "Done by a.b: PR 1"},
		"Done by inside a note": {"Lead: it was Done by a.b: PR 1", ""},
	} {
		assert.Equal(t, c.want, work.DoneReason(api.WorkItem{Notes: c.notes}), name)
	}
}

func TestNothingAwaitsMeWhileIDoNotKnowWhoIAm(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: workList()})
	assert.Empty(t, work.AwaitingMyApproval(s))
}
