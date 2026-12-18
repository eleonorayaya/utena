package work_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/work"
)

func approvalItem(id, typ, status, assignee, creator string, labels ...string) string {
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = fmt.Sprintf("%q", l)
	}
	return fmt.Sprintf(`{"id":%q,"title":"T","status":%q,"issue_type":%q,"assignee":%q,"created_by":%q,"labels":[%s]}`, id, status, typ, assignee, creator, strings.Join(quoted, ","))
}

func requireRule(t *testing.T, err error, contains string) {
	t.Helper()
	var rule *work.RuleError
	require.True(t, errors.As(err, &rule), "want a rule error, got %v", err)
	assert.Contains(t, rule.Msg, contains)
}

func TestApprover_LabelsAreWrittenAtCreate(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("create", "ut-9\n", "", 0)
	f.shim.ReplyFor("show", array(approvalItem("ut-1", "epic", "open", "", "owner", "project:alpha")), "", 0)
	ctx := context.Background()

	_, err := f.client.NewGoal(ctx, "owner", "G", "alpha", "person:ann", nil, nil)
	require.NoError(t, err)
	_, err = f.client.NewTask(ctx, "owner", "T", "ut-1", "", "none", []string{"ut-0"}, []string{"role:x"}, nil)
	require.NoError(t, err)
	_, err = f.client.NewGoal(ctx, "owner", "G", "alpha", "ws.impl", nil, nil)
	require.NoError(t, err)
	_, err = f.client.NewGoal(ctx, "owner", "G", "alpha", "a,b", nil, nil)
	require.ErrorIs(t, err, work.ErrInvalid)

	assert.Equal(t, [][]string{
		append(f.prefix(), "create", "--title=G", "-t", "epic", "-l", "project:alpha,utena:approver:person:ann", "--silent", "--id=g-1"),
		append(f.prefix(), "show", "ut-1", "--json", "--readonly"),
		append(f.prefix(), "create", "--title=T", "-t", "task", "--parent", "ut-1", "--deps", "ut-0", "-l", "project:alpha,utena:approver:none,role:x", "--silent"),
		append(f.prefix(), "create", "--title=G", "-t", "epic", "-l", "project:alpha,utena:approver:ws.impl", "--silent", "--id=g-2"),
	}, argsOf(f))
}

func TestApprover_TheReservedPrefixIsHiddenAndRefused(t *testing.T) {
	t.Parallel()
	it := work.Item{Labels: []string{"project:alpha", "utena:approver:person:ann", "utena:done", "role:x"}}

	assert.Equal(t, []string{"role:x"}, it.Tags())
	assert.Equal(t, []string{"role:x"}, it.API().Tags)
	for _, tag := range []string{"utena:done", "utena:approver:none", "utena:x"} {
		require.Error(t, api.ValidateTag(tag), tag)
		require.ErrorIs(t, work.ValidateTag(tag), work.ErrInvalid, tag)
	}
	require.NoError(t, api.ValidateTag("utena"))
}

func TestApprover_TheEffectiveApproverIsTheLabelOrTheCreator(t *testing.T) {
	t.Parallel()
	labelled := work.Item{Type: "task", Creator: "owner", Labels: []string{"utena:approver:person:ann", "utena:done"}, Status: "in_progress"}
	legacy := work.Item{Creator: "person:bob", Status: "in_progress"}

	got := labelled.API()
	assert.Equal(t, "person:ann", got.Approver)
	assert.False(t, got.ApproverDefault)
	assert.True(t, got.Done)
	got = legacy.API()
	assert.Equal(t, "person:bob", got.Approver)
	assert.True(t, got.ApproverDefault)
	assert.False(t, got.Done)
	assert.False(t, work.Item{Status: "closed", Labels: []string{"utena:done"}}.Marked(), "a closed item is not awaiting anything")
	assert.Equal(t, "it is awaiting approval", labelled.NotReady())
}

func TestDone_TheStateRules(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		item string
		kids string
		who  string
		msg  string
	}{
		"not the assignee":  {approvalItem("ut-1.1", "task", "in_progress", "ws.b", "owner", "utena:approver:owner"), "[]", "ws.a", "held by ws.b, not ws.a"},
		"nobody holds it":   {approvalItem("ut-1.1", "task", "open", "", "owner", "utena:approver:owner"), "[]", "ws.a", "held by nobody"},
		"already marked":    {approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:owner", "utena:done"), "[]", "ws.a", "already done"},
		"closed":            {approvalItem("ut-1.1", "task", "closed", "ws.a", "owner", "utena:approver:owner"), "[]", "ws.a", "is closed"},
		"a gate":            {approvalItem("ut-g", "gate", "open", "ws.a", "owner"), "[]", "ws.a", "only tasks and goals"},
		"an open subtask":   {approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:owner"), array(approvalItem("ut-1.1.1", "task", "open", "", "owner")), "ws.a", "has open tasks (ut-1.1.1)"},
		"an open goal task": {approvalItem("ut-1", "epic", "in_progress", "ws.a", "owner", "utena:approver:owner"), array(approvalItem("ut-1.1", "task", "closed", "", "owner"), approvalItem("ut-1.2", "task", "in_progress", "", "owner")), "ws.a", "has open tasks (ut-1.2)"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)
			f.shim.ReplyFor("show", array(tc.item), "", 0)
			f.shim.ReplyFor("children", tc.kids, "", 0)

			err := f.client.Done(context.Background(), tc.who, "ut-1.1", "")

			requireRule(t, err, tc.msg)
			assert.Empty(t, writes(f))
		})
	}
}

func TestDone_ANoneApproverClosesAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:none")), "", 0)
	f.shim.ReplyFor("children", "[]", "", 0)

	require.NoError(t, f.client.Done(context.Background(), "ws.a", "ut-1.1", "all good"))

	assert.Equal(t, [][]string{{"--actor", "ws.a", "-C", f.work.Dir, "close", "ut-1.1", "--reason=done by ws.a: all good"}}, writes(f))
}

func writes(f *fixture) [][]string {
	var out [][]string
	for _, c := range f.shim.Calls() {
		switch c.Args[4] {
		case "show", "children", "list":
		default:
			out = append(out, c.Args)
		}
	}
	return out
}

func TestDone_AnApproverMarksTheItemAndNotesTheReason(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:person:ann")), "", 0)
	f.shim.ReplyFor("children", "[]", "", 0)

	require.NoError(t, f.client.Done(context.Background(), "ws.a", "ut-1.1", "see the PR"))

	assert.Equal(t, [][]string{
		{"--actor", "ws.a", "-C", f.work.Dir, "note", "ut-1.1", "--", "Done by ws.a: see the PR"},
		{"--actor", "ws.a", "-C", f.work.Dir, "label", "add", "ut-1.1", "utena:done"},
	}, writes(f))
}

func TestDone_ALegacyItemGetsItsCreatorAsTheApproverWithTheMarker(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "person:bob")), "", 0)
	f.shim.ReplyFor("children", "[]", "", 0)

	require.NoError(t, f.client.Done(context.Background(), "ws.a", "ut-1.1", ""))

	assert.Equal(t, [][]string{{"--actor", "ws.a", "-C", f.work.Dir, "label", "add", "ut-1.1", "utena:approver:person:bob,utena:done"}}, writes(f))
}

func TestApprove_TheStateRulesAndTheClose(t *testing.T) {
	t.Parallel()
	marked := approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:person:ann", "utena:done")
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:person:ann")), "", 0)
	requireRule(t, f.client.Approve(context.Background(), "person:ann", "ut-1.1", ""), "nothing awaits approval")

	f.shim.ReplyFor("show", array(marked), "", 0)
	requireRule(t, f.client.Approve(context.Background(), "person:bob", "ut-1.1", ""), "awaits approval by person:ann, not person:bob")
	assert.Empty(t, writes(f))

	require.NoError(t, f.client.Approve(context.Background(), "person:ann", "ut-1.1", "looks right"))
	assert.Equal(t, [][]string{{"--actor", "person:ann", "-C", f.work.Dir, "close", "ut-1.1", "--force", "--reason=approved by person:ann: looks right"}}, writes(f))
}

func TestApprove_ALongReasonGoesInFullToANote(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:person:ann", "utena:done")), "", 0)
	long := "first line\nsecond line"

	require.NoError(t, f.client.Approve(context.Background(), "person:ann", "ut-1.1", long))

	w := writes(f)
	require.Len(t, w, 2)
	assert.Equal(t, []string{"--actor", "person:ann", "-C", f.work.Dir, "note", "ut-1.1", "--", "approved by person:ann:\n" + long}, w[0])
	assert.Contains(t, w[1][len(w[1])-1], "approved by person:ann: first line (full text in the notes)")
}

func TestSendBack_NotesTheReasonAndRemovesTheMarkOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:person:ann", "utena:done")), "", 0)

	require.ErrorIs(t, f.client.SendBack(context.Background(), "person:ann", "ut-1.1", ""), work.ErrInvalid)
	requireRule(t, f.client.SendBack(context.Background(), "person:bob", "ut-1.1", "no"), "awaits approval by person:ann")
	assert.Empty(t, writes(f))

	require.NoError(t, f.client.SendBack(context.Background(), "person:ann", "ut-1.1", "tests missing"))

	assert.Equal(t, [][]string{
		{"--actor", "person:ann", "-C", f.work.Dir, "note", "ut-1.1", "--", "Sent back by person:ann: tests missing"},
		{"--actor", "person:ann", "-C", f.work.Dir, "label", "remove", "ut-1.1", "utena:done"},
	}, writes(f))
}

func TestSendBack_AGoalAlreadyMarkedIsSentBackAndThenClosesAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	marked := approvalItem("ut-1", "epic", "in_progress", "ws.a", "owner", "utena:approver:person:ann", "utena:done")
	f.shim.ReplyFor("show", array(marked), "", 0)

	require.NoError(t, f.client.SendBack(context.Background(), "person:ann", "ut-1", "one task is missing"))

	assert.Equal(t, [][]string{
		{"--actor", "person:ann", "-C", f.work.Dir, "note", "ut-1", "--", "Sent back by person:ann: one task is missing"},
		{"--actor", "person:ann", "-C", f.work.Dir, "label", "remove", "ut-1", "utena:done"},
	}, writes(f))

	f2 := newFixture(t, time.Minute)
	f2.shim.ReplyFor("show", array(approvalItem("ut-1", "epic", "in_progress", "ws.a", "owner", "utena:approver:person:ann")), "", 0)
	f2.shim.ReplyFor("children", "[]", "", 0)
	require.NoError(t, f2.client.Done(context.Background(), "ws.a", "ut-1", ""))
	assert.Equal(t, [][]string{{"--actor", "ws.a", "-C", f2.work.Dir, "close", "ut-1", "--reason=done by ws.a"}}, writes(f2))
}

func TestNewTask_ReopensAMarkedParentAndKeepsItsHolder(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("create", "ut-1.2\n", "", 0)
	f.shim.ReplyFor("show", array(approvalItem("ut-1", "task", "in_progress", "ws.a", "owner", "project:alpha", "utena:approver:person:ann", "utena:done")), "", 0)

	id, err := f.client.NewTask(context.Background(), "ws.a", "T", "ut-1", "", "none", nil, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, "ut-1.2", id)
	assert.Equal(t, [][]string{
		{"--actor", "ws.a", "-C", f.work.Dir, "create", "--title=T", "-t", "task", "--parent", "ut-1", "-l", "project:alpha,utena:approver:none", "--silent"},
		{"--actor", "ws.a", "-C", f.work.Dir, "label", "remove", "ut-1", "utena:done"},
	}, writes(f))
}

func TestNewTask_LeavesAnUnmarkedParentAlone(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("create", "ut-1.2\n", "", 0)
	f.shim.ReplyFor("show", array(approvalItem("ut-1", "task", "in_progress", "ws.a", "owner", "project:alpha")), "", 0)

	_, err := f.client.NewTask(context.Background(), "ws.a", "T", "ut-1", "", "none", nil, nil, nil)

	require.NoError(t, err)
	assert.Len(t, writes(f), 1)
}

func TestMarked_ReleaseIsRefusedWithNoCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	err := f.client.Release(context.Background(), work.Item{ID: "ut-1.1", Status: "in_progress", Assignee: "ws.a", Labels: []string{"utena:done"}})

	requireRule(t, err, "work approve or work send-back")
	assert.Empty(t, f.shim.Calls())
}

func TestMarked_ClaimReadyNeverHandsOutAMarkedItem(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("ready", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:done")), "", 0)

	_, err := f.client.ClaimReady(context.Background(), "ws.a", "ut-1", nil)

	requireRule(t, err, "awaiting approval")
}

func TestMarked_TheOpenListDropsMarkedItems(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "project:alpha", "utena:done"), approvalItem("ut-1.2", "task", "in_progress", "ws.b", "owner", "project:alpha")), "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.2"}, idsOf(got.Items))
}

func TestList_AnAssigneeListLeavesOutMarkedItemsUnlessDoneOrAll(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:done"), approvalItem("ut-1.2", "task", "in_progress", "ws.a", "owner")), "", 0)

	for name, o := range map[string]work.ListOptions{
		"assignee": {Assignee: "ws.a"},
		"approver": {Approver: "person:ann"},
	} {
		got, err := f.client.List(context.Background(), "owner", o)
		require.NoError(t, err, name)
		assert.Equal(t, []string{"ut-1.2"}, idsOf(got), name)
	}
	got, err := f.client.List(context.Background(), "owner", work.ListOptions{Assignee: "ws.a", Done: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1", "ut-1.2"}, idsOf(got), "state done keeps what bd returned (bd filters on the label)")
	got, err = f.client.List(context.Background(), "owner", work.ListOptions{Assignee: "ws.a", All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1", "ut-1.2"}, idsOf(got))
}

func TestList_TheApprovalFiltersGoToBd(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:done"), approvalItem("ut-1.2", "task", "closed", "ws.a", "owner", "utena:done")), "", 0)

	got, err := f.client.List(context.Background(), "owner", work.ListOptions{Assignee: "ws.a", Approver: "person:ann", Done: true})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1"}, idsOf(got), "a closed item is not awaiting approval")
	assert.Equal(t, [][]string{append(f.prefix(), "list", "--json", "--limit", "100", "--assignee", "ws.a", "-l", "utena:approver:person:ann", "-l", "utena:done", "--readonly")}, argsOf(f))
}

func TestSetAssignee_ClearsWithAnEmptyValue(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	require.NoError(t, f.client.SetAssignee(context.Background(), "ut-1", ""))

	assert.Equal(t, [][]string{append(f.prefix(), "update", "ut-1", "--assignee", "")}, argsOf(f))
}

func TestDone_AGoalClosesAtOnceWhateverItsApprover(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1", "epic", "in_progress", "ws.a", "owner", "utena:approver:person:ann")), "", 0)
	f.shim.ReplyFor("children", array(approvalItem("ut-1.1", "task", "closed", "", "owner")), "", 0)

	require.NoError(t, f.client.Done(context.Background(), "ws.a", "ut-1", "all merged"))

	assert.Equal(t, [][]string{{"--actor", "ws.a", "-C", f.work.Dir, "close", "ut-1", "--reason=done by ws.a: all merged"}}, writes(f))
}

func TestDone_AGoalHeldByAnotherClosesOnlyByManage(t *testing.T) {
	t.Parallel()
	goal := approvalItem("ut-1", "epic", "in_progress", "ws.a", "owner", "utena:approver:owner")
	done := array(approvalItem("ut-1.1", "task", "closed", "", "owner"))
	open := array(approvalItem("ut-1.1", "task", "open", "", "owner"))
	manage := work.ByManage(context.Background())

	t.Run("a manager closes it", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, time.Minute)
		f.shim.ReplyFor("show", array(goal), "", 0)
		f.shim.ReplyFor("children", done, "", 0)
		require.NoError(t, f.client.Done(manage, "person:eleonora", "ut-1", ""))
		assert.Equal(t, [][]string{{"--actor", "person:eleonora", "-C", f.work.Dir, "close", "ut-1", "--reason=done by person:eleonora"}}, writes(f))
	})
	t.Run("without manage it is refused", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, time.Minute)
		f.shim.ReplyFor("show", array(goal), "", 0)
		f.shim.ReplyFor("children", done, "", 0)
		requireRule(t, f.client.Done(context.Background(), "ws.b", "ut-1", ""), "held by ws.a, not ws.b")
		assert.Empty(t, writes(f))
	})
	t.Run("open tasks still refuse a manager", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, time.Minute)
		f.shim.ReplyFor("show", array(goal), "", 0)
		f.shim.ReplyFor("children", open, "", 0)
		requireRule(t, f.client.Done(manage, "person:eleonora", "ut-1", ""), "has open tasks (ut-1.1)")
		assert.Empty(t, writes(f))
	})
	t.Run("a task is unchanged", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, time.Minute)
		f.shim.ReplyFor("show", array(approvalItem("ut-1.1", "task", "in_progress", "ws.a", "owner", "utena:approver:owner")), "", 0)
		f.shim.ReplyFor("children", "[]", "", 0)
		requireRule(t, f.client.Done(manage, "person:eleonora", "ut-1.1", ""), "held by ws.a, not person:eleonora")
		assert.Empty(t, writes(f))
	})
}

func TestApprove_AGoalAlreadyMarkedStillCloses(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", array(approvalItem("ut-1", "epic", "in_progress", "ws.a", "owner", "utena:approver:owner", "utena:done")), "", 0)

	require.NoError(t, f.client.Approve(context.Background(), "owner", "ut-1", ""))

	assert.Equal(t, [][]string{{"--actor", "owner", "-C", f.work.Dir, "close", "ut-1", "--force", "--reason=approved by owner"}}, writes(f))
}

func TestList_ApprovalListsShowTasksAndMarkedGoalsOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(
		approvalItem("ut-1", "epic", "in_progress", "ws.a", "owner", "utena:approver:owner"),
		approvalItem("ut-2", "epic", "in_progress", "ws.a", "owner", "utena:approver:owner", "utena:done"),
		approvalItem("ut-3.1", "task", "in_progress", "ws.a", "owner", "utena:approver:owner", "utena:done"),
		approvalItem("ut-3.2", "task", "open", "", "owner", "utena:approver:owner")), "", 0)

	got, err := f.client.List(context.Background(), "owner", work.ListOptions{Approver: "owner"})
	require.NoError(t, err)
	assert.Equal(t, []string{"ut-3.2"}, idsOf(got), "an approver list leaves out marked items as before, and unmarked goals")

	got, err = f.client.List(context.Background(), "owner", work.ListOptions{Approver: "owner", Done: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"ut-2", "ut-3.1", "ut-3.2"}, idsOf(got), "bd filters on the label; the unmarked goal is dropped")
}
