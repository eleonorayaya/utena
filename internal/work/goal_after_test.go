package work_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

func TestClient_AddAfterOnAGoalSendsDepAdd(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"g-2","title":"G","status":"open","issue_type":"epic"}]`, "", 0)

	err := f.client.AddAfter(context.Background(), "owner", "g-2", []string{"g-1"})

	require.NoError(t, err)
	assert.Equal(t, [][]string{{"show", "g-2", "--json", "--readonly"}, {"dep", "add", "g-2", "g-1"}}, f.args())
}

func TestClient_AddAfterRefusesAGateWithNothingSent(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"g-9","title":"G","status":"open","issue_type":"gate"}]`, "", 0)

	err := f.client.AddAfter(context.Background(), "owner", "g-9", []string{"g-1"})

	assert.ErrorIs(t, err, work.ErrInvalid)
	assert.Equal(t, [][]string{{"show", "g-9", "--json", "--readonly"}}, f.args())
}

func TestClient_AddAfterRefusesAGoalWaitingOnItselfOrItsOwnTasks(t *testing.T) {
	t.Parallel()
	for _, dep := range []string{"g-2", "g-2.1", "g-2.1.3"} {
		f := newFixture(t, time.Minute)
		f.shim.ReplyFor("show", `[{"id":"g-2","title":"G","status":"open","issue_type":"epic"}]`, "", 0)

		err := f.client.AddAfter(context.Background(), "owner", "g-2", []string{dep})

		var rule *work.RuleError
		require.ErrorAs(t, err, &rule, dep)
		assert.Contains(t, err.Error(), dep)
		assert.Equal(t, [][]string{{"show", "g-2", "--json", "--readonly"}}, f.args(), dep)
	}
}

func TestClient_AddAfterAllowsAGoalToWaitOnASiblingWithALikePrefix(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"g-2","title":"G","status":"open","issue_type":"epic"}]`, "", 0)

	require.NoError(t, f.client.AddAfter(context.Background(), "owner", "g-2", []string{"g-22"}))
}

func TestClient_NewGoalWithAfterSendsDeps(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("create", "g-5\n", "", 0)

	id, err := f.client.NewGoal(context.Background(), "owner", "T", "p", "owner", []string{"g-1", "t-2"}, nil)

	require.NoError(t, err)
	assert.Equal(t, "g-5", id)
	assert.Equal(t, [][]string{{"create", "--title=T", "-t", "epic", "--deps", "g-1,t-2", "-l", "project:p,utena:approver:owner", "--silent", "--id=g-1"}}, f.args())
}

func TestClient_GoalWaitSaysWhichOpenItemTheGoalWaitsFor(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"g-2","title":"G","status":"open","issue_type":"epic","dependencies":[{"depends_on_id":"g-1","type":"blocks","status":"in_progress"}]}]`, "", 0)

	reason, err := f.client.GoalWait(context.Background(), "owner", work.Item{ID: "g-2.1", Type: "task", Parent: "g-2"})

	require.NoError(t, err)
	assert.Equal(t, "its goal g-2 waits for g-1 (in_progress)", reason)
	assert.Equal(t, [][]string{{"show", "g-2", "--json", "--readonly"}}, f.args())
}

func TestClient_GoalWaitFollowsASubtaskUpThroughItsTasksToTheGoal(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyWhen([]string{"show", "g-2.1"}, `[{"id":"g-2.1","title":"T","status":"open","issue_type":"task","parent":"g-2"}]`, "", 0)
	f.shim.ReplyWhen([]string{"show", "g-2"}, `[{"id":"g-2","title":"G","status":"open","issue_type":"epic","dependencies":[{"depends_on_id":"g-1","type":"blocks","status":"open"}]}]`, "", 0)

	reason, err := f.client.GoalWait(context.Background(), "owner", work.Item{ID: "g-2.1.1", Type: "task", Parent: "g-2.1"})

	require.NoError(t, err)
	assert.Equal(t, "its goal g-2 waits for g-1 (open)", reason)
	assert.Equal(t, [][]string{{"show", "g-2.1", "--json", "--readonly"}, {"show", "g-2", "--json", "--readonly"}}, f.args())
}

func TestClient_GoalWaitIsEmptyWhenTheAwaitedItemIsClosed(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"g-2","title":"G","status":"open","issue_type":"epic","dependencies":[{"depends_on_id":"g-1","type":"blocks","status":"closed"}]}]`, "", 0)

	reason, err := f.client.GoalWait(context.Background(), "owner", work.Item{ID: "g-2.1", Type: "task", Parent: "g-2"})

	require.NoError(t, err)
	assert.Empty(t, reason)
}

func TestClient_GoalWaitReadsNothingForAnItemWithoutAParent(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	reason, err := f.client.GoalWait(context.Background(), "owner", work.Item{ID: "g-2", Type: "epic"})

	require.NoError(t, err)
	assert.Empty(t, reason)
	assert.Empty(t, f.args())
}
