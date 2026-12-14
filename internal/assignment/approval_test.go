package assignment_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/model"
)

func TestCaller_ALoginWithOnlyAUuidForASubjectIsNamedByIt(t *testing.T) {
	t.Parallel()
	svc := newService(newWorld(t))
	uuid := "0b1f3c9e-6a52-4d0f-9d57-2f3d1e8a7c10"

	got, err := svc.Caller(api.WithSubject(context.Background(), uuid), "")
	require.NoError(t, err)
	assert.Equal(t, "person:"+uuid, got.Actor)

	got, err = svc.Caller(api.WithUsername(api.WithSubject(context.Background(), uuid), "ann"), "")
	require.NoError(t, err)
	assert.Equal(t, "person:ann", got.Actor)

	got, err = svc.Caller(api.WithSubject(context.Background(), "ann.lee"), "")
	require.NoError(t, err)
	assert.Equal(t, "person:ann.lee", got.Actor)

	_, err = svc.Caller(api.WithSubject(context.Background(), "not a name!"), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the login has no usable name")
}

func TestCaller_OnlyALoginNamedByAUuidIsLeftOutOfThePeople(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	svc := newService(w)
	ctx := context.Background()
	uuid := "0b1f3c9e-6a52-4d0f-9d57-2f3d1e8a7c10"

	_, err := svc.Caller(api.WithSubject(ctx, uuid), "")
	require.NoError(t, err)
	var n int64
	require.NoError(t, w.utena.DB.Gorm().Model(&model.Person{}).Count(&n).Error)
	assert.Zero(t, n, "a uuid-named login is not recorded")

	_, err = svc.Caller(api.WithSubject(ctx, "ann.lee"), "")
	require.NoError(t, err)
	var names []string
	require.NoError(t, w.utena.DB.Gorm().Model(&model.Person{}).Pluck("name", &names).Error)
	assert.Equal(t, []string{"ann.lee"}, names, "a login named by a non-uuid sub is recorded")
}

func approvalWorkItem(id, typ, status, assignee, creator string, labels ...string) string {
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = fmt.Sprintf("%q", l)
	}
	return fmt.Sprintf(`{"id":%q,"title":"T","status":%q,"issue_type":%q,"assignee":%q,"created_by":%q,"labels":[%s]}`, id, status, typ, assignee, creator, strings.Join(quoted, ","))
}

func (w *world) createLabels() []string {
	var out []string
	for _, c := range w.utena.Work.Shim.Calls() {
		if c.Args[4] == "create" {
			for i, a := range c.Args {
				if a == "-l" {
					out = append(out, c.Args[i+1])
				}
			}
		}
	}
	return out
}

func TestWorkNew_TheApproverIsResolvedAndCheckedBeforeAnyCreate(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	w.utena.Work.Shim.ReplyFor("create", "ut-9\n", "", 0)
	ctx := context.Background()
	for _, approver := range []string{"", "me", "none", "person:ann", "ws-a.impl"} {
		_, err := w.c.NewWork(ctx, api.NewWorkRequest{Title: "G", Project: "alpha", Approver: approver})
		require.NoError(t, err, approver)
	}

	assert.Equal(t, []string{
		"project:alpha,utena:approver:owner",
		"project:alpha,utena:approver:owner",
		"project:alpha,utena:approver:none",
		"project:alpha,utena:approver:person:ann",
		"project:alpha,utena:approver:ws-a.impl",
	}, w.createLabels())

	for approver, want := range map[string]apperror.Category{"ws-a.ghost": apperror.NotFound, "ann": apperror.Invalid, "person:a b": apperror.Invalid, "WS.x": apperror.Invalid} {
		_, err := w.c.NewWork(ctx, api.NewWorkRequest{Title: "G", Project: "alpha", Approver: approver})
		require.Error(t, err, approver)
		assert.Equal(t, want, category(t, err), approver)
	}
	assert.Len(t, w.createLabels(), 5, "a refused approver makes no create")
}

func TestWorkDone_ARouteForEachVerbAndItsStateRules(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("children", "[]", "", 0)

	shim.ReplyFor("show", items(approvalWorkItem("ut-1.1", "task", "in_progress", "owner", "owner", "utena:approver:none")), "", 0)
	require.NoError(t, w.c.DoneWork(ctx, "ut-1.1", "fine"))

	shim.ReplyFor("show", items(approvalWorkItem("ut-1.1", "task", "in_progress", "ws-a.impl", "owner", "utena:approver:owner")), "", 0)
	err := w.c.DoneWork(ctx, "ut-1.1", "")
	require.Error(t, err)
	assert.Equal(t, apperror.Conflict, category(t, err))

	shim.ReplyFor("show", items(approvalWorkItem("ut-1.1", "task", "in_progress", "owner", "owner", "utena:approver:owner", "utena:done")), "", 0)
	require.NoError(t, w.c.ApproveWork(ctx, "ut-1.1", ""))
	require.NoError(t, w.c.SendBackWork(ctx, "ut-1.1", "redo"))
	assert.Equal(t, apperror.Invalid, category(t, w.c.SendBackWork(ctx, "ut-1.1", "")))

	shim.ReplyFor("show", items(approvalWorkItem("ut-1.1", "task", "in_progress", "owner", "owner", "utena:approver:person:ann", "utena:done")), "", 0)
	assert.Equal(t, apperror.Conflict, category(t, w.c.ApproveWork(ctx, "ut-1.1", "")))
}

func TestWorkList_TheFiltersResolveMeAndAreChecked(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("list", items(approvalWorkItem("ut-1.1", "task", "in_progress", "owner", "owner", "utena:approver:owner", "utena:done"), approvalWorkItem("ut-1.2", "task", "in_progress", "owner", "ws-a.impl")), "", 0)

	got, err := w.c.ListWork(ctx, api.WorkQuery{Assignee: "me", Approver: "me", Done: true})
	require.NoError(t, err)
	assert.Len(t, got.Items, 2)
	calls := shim.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, []string{"list", "--json", "--limit", "100", "--assignee", "owner", "-l", "utena:approver:owner", "-l", "utena:done", "--readonly"}, calls[0].Args[4:])

	got, err = w.c.ListWork(ctx, api.WorkQuery{Creator: "ws-a.impl"})
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	assert.Equal(t, "ut-1.2", got.Items[0].ID)

	for _, q := range []api.WorkQuery{{Assignee: "ann"}, {Approver: "person:"}, {Creator: "x"}, {Done: true, Ready: true}, {Assignee: "me", Blocked: true}} {
		_, err := w.c.ListWork(ctx, q)
		require.Error(t, err, fmt.Sprint(q))
		assert.Equal(t, apperror.Invalid, category(t, err), fmt.Sprint(q))
	}
}

func TestWorkAssign_AGoalGivenToAnAgentGetsThatAgentAsHolderAndReleaseClearsIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(workItem("ut-7", "epic", "ws-a.impl", "project:alpha")), "", 0)
	shim.ReplyFor("list", "[]", "", 0)

	require.NoError(t, w.c.AssignWork(ctx, "ut-7", "ws-a", "impl"))
	require.Error(t, w.c.AssignWork(ctx, "ut-7", "ws-a", "ghost"))
	require.NoError(t, w.c.ReleaseWork(ctx, "ut-7"))

	var updates [][]string
	for _, c := range shim.Calls() {
		if c.Args[4] == "update" {
			updates = append(updates, c.Args[4:])
		}
	}
	assert.Equal(t, [][]string{{"update", "ut-7", "--assignee", "ws-a.impl"}, {"update", "ut-7", "--assignee", ""}}, updates)
	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	assert.Empty(t, goals)
}

func TestWorkDone_AGoalGivenToAnAgentIsClosedByThatAgent(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	ctx := context.Background()
	shim := w.utena.Work.Shim
	goal := approvalWorkItem("ut-7", "epic", "in_progress", "ws-a.impl", "owner", "project:alpha", "utena:approver:owner")
	shim.ReplyFor("show", items(goal), "", 0)
	shim.ReplyFor("list", "[]", "", 0)
	shim.ReplyFor("children", items(approvalWorkItem("ut-7.1", "task", "closed", "", "owner")), "", 0)
	require.NoError(t, w.c.AssignWork(ctx, "ut-7", "ws-a", "impl"))

	holder := assignment.Caller{Actor: "ws-a.impl", Workspace: "ws-a", Agent: "impl"}
	require.NoError(t, newService(w).Done(ctx, holder, "ut-7", "all tasks closed"))
	err := newService(w).Done(ctx, assignment.Caller{Actor: "ws-a.other", Workspace: "ws-a", Agent: "other"}, "ut-7", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "held by ws-a.impl, not ws-a.other")

	var writes [][]string
	for _, c := range shim.Calls() {
		if c.Args[4] == "label" || c.Args[4] == "close" {
			writes = append(writes, c.Args[4:])
		}
	}
	assert.Equal(t, [][]string{{"close", "ut-7", "--reason=done by ws-a.impl: all tasks closed"}}, writes)
}

func TestWorkRelease_AMarkedTaskIsKeptByEveryReleasePath(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	ctx := context.Background()
	shim := w.utena.Work.Shim
	marked := approvalWorkItem("ut-pj.1", "task", "in_progress", "ws-a.impl", "owner", "utena:approver:owner", "utena:done")
	shim.ReplyFor("show", items(marked), "", 0)
	shim.ReplyFor("list", items(marked, approvalWorkItem("ut-pj.2", "task", "in_progress", "ws-a.impl", "owner")), "", 0)

	for name, err := range map[string]error{
		"work release":      w.c.ReleaseWork(ctx, "ut-pj.1"),
		"agent release":     w.c.ReleaseAgent(ctx, "ws-a", "impl"),
		"workspace release": w.c.ReleaseWorkspace(ctx, "ws-a"),
	} {
		require.Error(t, err, name)
		assert.Equal(t, apperror.Conflict, category(t, err), name)
		assert.Contains(t, err.Error(), "work approve or work send-back", name)
	}
	for _, c := range shim.Calls() {
		assert.NotEqual(t, "unclaim", c.Args[4], "nothing is unclaimed, not even the unmarked task")
	}
}

func TestWorkTake_AMarkedTaskIsNotFreeEvenForItsHolder(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(approvalWorkItem("ut-1.1", "task", "in_progress", "owner", "owner", "utena:done")), "", 0)

	_, err := w.c.TakeWork(context.Background(), "ut-1.1")

	require.Error(t, err)
	assert.Equal(t, apperror.Conflict, category(t, err))
	assert.Contains(t, err.Error(), "awaiting approval")
}
