package assignment_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
)

func category(t *testing.T, err error) apperror.Category {
	t.Helper()
	var apiErr *api.Error
	require.ErrorAs(t, err, &apiErr)
	return apiErr.Category
}

func TestAssign_IsIdempotentForTheSameWorkspace(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()

	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))

	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "alpha"}}, goals)
	assert.EqualValues(t, 1, w.rows())
}

func TestAssign_TheSameWorkspaceWithAnotherProjectUpdatesTheRow(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))

	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "beta"))

	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "beta"}}, goals)
	assert.EqualValues(t, 1, w.rows())
}

func TestAssign_ASecondWorkspaceGetsAConflictWhateverProjectItNames(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))

	for _, project := range []string{"alpha", "beta"} {
		err := w.c.AssignGoal(ctx, "ws-b", "ut-1", project)

		require.Error(t, err, project)
		assert.Equal(t, apperror.Conflict, category(t, err))
		assert.Equal(t, "goal ut-1 is held by workspace ws-a", err.Error())
	}
	assert.EqualValues(t, 1, w.rows())
}

func TestAssign_AfterAProjectChangeAnInterruptedMoveLeavesAnotherWorkspaceStillRefused(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	require.NoError(t, w.c.SetGoalProject(ctx, "box", "ut-1", "beta"))

	err := w.c.AssignGoal(ctx, "ws-b", "ut-1", "alpha")

	require.Error(t, err)
	assert.Equal(t, apperror.Conflict, category(t, err))
	assert.EqualValues(t, 1, w.rows())
	holder, err := w.c.GoalHolder(ctx, "box", "ut-1")
	require.NoError(t, err)
	assert.Equal(t, api.GoalHolder{ID: "ut-1", Project: "beta", Workspace: "ws-a"}, holder)
}

func TestAssign_UnknownWorkspaceAndUnknownProjectAre404(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()

	assert.Equal(t, apperror.NotFound, category(t, w.c.AssignGoal(ctx, "nows", "ut-1", "alpha")))
	assert.Equal(t, apperror.NotFound, category(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "nope")))
	assert.EqualValues(t, 0, w.rows())
}

func TestAssign_TheProjectIsLookedUpByNameOnAnyHost(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()

	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "solo"))
	err := w.c.AssignGoal(ctx, "ws-a", "ut-2", "nope")
	require.Error(t, err)
	assert.Equal(t, apperror.NotFound, category(t, err))
	assert.Equal(t, "project nope is not known", err.Error())

	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "solo"}}, goals)
}

func TestAssign_TheGoalIsUniquePerHostNotAcrossHosts(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()

	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	require.NoError(t, w.c.AssignGoal(ctx, "ws-far", "ut-1", "gamma"))

	assert.EqualValues(t, 2, w.rows())
}

func TestAssign_BadInputIsInvalid(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()

	assert.Equal(t, apperror.Invalid, category(t, w.c.AssignGoal(ctx, "ws-a", "bad id", "alpha")))
	assert.Equal(t, apperror.Invalid, category(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "Bad Name")))
	assert.EqualValues(t, 0, w.rows())
}

func TestRelease_Is204ThenNotFound(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))

	require.NoError(t, w.c.ReleaseGoal(ctx, "ws-a", "ut-1"))
	err := w.c.ReleaseGoal(ctx, "ws-a", "ut-1")

	require.Error(t, err)
	assert.Equal(t, apperror.NotFound, category(t, err))
	assert.EqualValues(t, 0, w.rows())
}

func TestRelease_ByAnotherWorkspaceIsNotFoundAndKeepsTheRow(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))

	err := w.c.ReleaseGoal(ctx, "ws-b", "ut-1")

	require.Error(t, err)
	assert.Equal(t, apperror.NotFound, category(t, err))
	assert.EqualValues(t, 1, w.rows())
	assert.Equal(t, apperror.NotFound, category(t, w.c.ReleaseGoal(ctx, "nows", "ut-1")))
}

func TestList_IsSortedByIdAndScopedToTheWorkspace(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()
	for _, id := range []string{"ut-9", "ut-10", "ut-2"} {
		require.NoError(t, w.c.AssignGoal(ctx, "ws-a", id, "alpha"))
	}
	require.NoError(t, w.c.AssignGoal(ctx, "ws-b", "ut-5", "beta"))

	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	none, err := w.c.ListGoals(ctx, "ws-far")
	require.NoError(t, err)

	assert.Equal(t, []api.Goal{{ID: "ut-10", Project: "alpha"}, {ID: "ut-2", Project: "alpha"}, {ID: "ut-9", Project: "alpha"}}, goals)
	assert.Empty(t, none)
	_, err = w.c.ListGoals(ctx, "nows")
	assert.Equal(t, apperror.NotFound, category(t, err))
}

func TestHolder_NamesTheWorkspaceAndProjectOrIsNotFound(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))

	holder, err := w.c.GoalHolder(ctx, "box", "ut-1")
	require.NoError(t, err)
	_, none := w.c.GoalHolder(ctx, "box", "ut-2")
	_, elsewhere := w.c.GoalHolder(ctx, "other", "ut-1")

	assert.Equal(t, api.GoalHolder{ID: "ut-1", Project: "alpha", Workspace: "ws-a"}, holder)
	require.Error(t, none)
	assert.Equal(t, apperror.NotFound, category(t, none))
	assert.Equal(t, apperror.NotFound, category(t, elsewhere))
}

func TestSetProject_Is204WithAndWithoutARow(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()

	require.NoError(t, w.c.SetGoalProject(ctx, "box", "ut-1", "beta"))
	assert.EqualValues(t, 0, w.rows())

	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	require.NoError(t, w.c.SetGoalProject(ctx, "box", "ut-1", "beta"))
	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "beta"}}, goals)
}

func TestSetProject_UnknownHostOrProjectIsNotFound(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	ctx := context.Background()

	assert.Equal(t, apperror.NotFound, category(t, w.c.SetGoalProject(ctx, "nohost", "ut-1", "alpha")))
	assert.Equal(t, apperror.NotFound, category(t, w.c.SetGoalProject(ctx, "box", "ut-1", "nope")))
}
