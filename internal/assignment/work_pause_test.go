package assignment_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestWorkPause_AnyCallerAnAgentIncludedMakesTheGateAnswers201AndNeedsNoScope(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)
	shim.ReplyFor("gate", `{"id":"ut-g5"}`, "", 0)

	id, err := w.c.As("ws-a", "impl", "").PauseWork(context.Background(), "ut-1.1", "waiting for the vendor")

	require.NoError(t, err)
	assert.Equal(t, "ut-g5", id)
	calls := shim.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, []string{"--actor", "ws-a.impl"}, calls[1].Args[:2])
	assert.Equal(t, []string{"gate", "create", "--type", "pause", "--blocks", "ut-1.1", "--title=waiting for the vendor", "--json"}, calls[1].Args[4:])
}

func TestWorkPause_RefusalsMapToTheirStatuses(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	shim := w.utena.Work.Shim
	var apiErr *api.Error

	require.ErrorAs(t, func() error { _, err := w.c.PauseWork(ctx, "ut-1.1", ""); return err }(), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
	assert.Empty(t, shim.Calls())

	shim.ReplyFor("show", "", "Issue ut-9 not found", 1)
	require.ErrorAs(t, func() error { _, err := w.c.PauseWork(ctx, "ut-9", "x"); return err }(), &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.Status)

	shim.ReplyFor("show", items(`{"id":"ut-1.1","title":"T","status":"closed","issue_type":"task"}`), "", 0)
	require.ErrorAs(t, func() error { _, err := w.c.PauseWork(ctx, "ut-1.1", "x"); return err }(), &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.Status)
}

func TestWorkResume_ClosesThePauseAnswers204AndRefusesAnItemThatIsNotPaused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)

	var apiErr *api.Error
	require.ErrorAs(t, w.c.ResumeWork(ctx, "ut-1.1", ""), &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.Status)
	assert.Contains(t, apiErr.Message, "is not paused")

	shim.ReplyFor("show", items(`{"id":"ut-1.1","title":"T","status":"open","issue_type":"task","dependencies":[{"id":"ut-g5","dependency_type":"blocks"}]}`), "", 0)
	shim.ReplyWhen([]string{"show", "ut-g5"}, items(`{"id":"ut-g5","title":"p","status":"open","issue_type":"gate","await_type":"pause"}`), "", 0)
	require.NoError(t, w.c.ResumeWork(ctx, "ut-1.1", "done waiting"))
	var closes [][]string
	for _, c := range shim.Calls() {
		if c.Args[4] == "close" {
			closes = append(closes, c.Args[4:])
		}
	}
	assert.Equal(t, [][]string{{"close", "ut-g5", "--reason=done waiting"}}, closes)
}
