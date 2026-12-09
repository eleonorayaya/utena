package workspace_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func TestRemove_AGuardRefusalIsExitOneAndTouchesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.newWS("w1")
	claims := &workspace.FakeClaims{GuardErr: &workspace.Error{Code: workspace.ExitExists, Err: errors.New("ready to merge")}}

	_, _, err := e.service.Remove(context.Background(), "", "", "w1", false, claims)

	var wsErr *workspace.Error
	if !errors.As(err, &wsErr) {
		t.Fatalf("not a workspace error: %v", err)
	}
	assert.Equal(t, workspace.ExitExists, wsErr.Code)
	assert.Equal(t, []string{"guard w1"}, claims.Ops())
	assert.True(t, e.exists("workspaces", "w1"))
}

func TestRemove_AHandBackFailureIsExitFourAndKeepsTheWorktrees(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.newWS("w1")
	claims := &workspace.FakeClaims{HandErr: errors.New("server: down")}

	_, _, err := e.service.Remove(context.Background(), "", "", "w1", false, claims)

	var wsErr *workspace.Error
	if !errors.As(err, &wsErr) {
		t.Fatalf("not a workspace error: %v", err)
	}
	assert.Equal(t, workspace.ExitRex, wsErr.Code)
	assert.Equal(t, "remove: the sessions are stopped and the worktrees were kept; claims were not all released: server: down; run workspace rm w1 again", err.Error())
	assert.True(t, e.exists("workspaces", "w1"))
	assert.Equal(t, []string{"guard w1", "handback w1"}, claims.Ops())
}

func TestRemove_TheHandBackRunsAfterThePreflightAndBeforeTheRemoveScript(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.newWS("w1")
	claims := &workspace.FakeClaims{OnHandBack: func() {
		_, err := os.Lstat(e.path("workspaces", "w1"))
		assert.NoError(t, err, "the workspace directory still exists while claims are handed back")
	}}

	_, _, err := e.service.Remove(context.Background(), "", "", "w1", false, claims)
	if err != nil {
		t.Fatal(err)
	}
	assert.False(t, e.exists("workspaces", "w1"))
	assert.Equal(t, []string{"guard w1", "handback w1"}, claims.Ops())
}

func TestRemove_AWorkspaceWithNoRowCallsNoHook(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	claims := &workspace.FakeClaims{}

	_, _, _ = e.service.Remove(context.Background(), "", "", "ghost", false, claims)

	assert.Empty(t, claims.Ops())
}
