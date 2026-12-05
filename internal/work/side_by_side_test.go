package work_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/work"
)

func TestClient_TallyOfThreeProjectsRunsNineCallsFourAtATimeAndKeepsTheOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.Rendezvous(4, 10*time.Second)
	for i, name := range []string{"a", "b", "c"} {
		n := i + 1
		count := fmt.Sprintf(`{"groups":[{"count":%d,"group":"open"}],"total":%d}`, n, n)
		f.shim.ReplyWhen([]string{"count", "-l", "project:" + name}, count, "", 0)
		f.shim.ReplyWhen([]string{"ready", "-l", "project:" + name}, array(tasks(n*10)...), "", 0)
		f.shim.ReplyWhen([]string{"blocked", "-l", "project:" + name}, array(tasks(n*100)...), "", 0)
	}

	got, err := f.client.Tally(context.Background(), []string{"a", "b", "c"})

	require.NoError(t, err)
	assert.Equal(t, []work.Tally{{Open: 1, Ready: 10, Blocked: 100}, {Open: 2, Ready: 20, Blocked: 200}, {Open: 3, Ready: 30, Blocked: 300}}, got)
	assert.Len(t, f.shim.Calls(), 9)
	assert.Equal(t, 4, f.shim.MaxOverlap())
}

func tasks(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = `{"issue_type":"task"}`
	}
	return out
}

func TestClient_TallyReturnsTheErrorOfAFailingCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyWhen([]string{"count", "-l", "project:a"}, tasksBy, "", 0)
	f.shim.ReplyWhen([]string{"ready", "-l", "project:a"}, "[]", "", 0)
	f.shim.ReplyWhen([]string{"blocked", "-l", "project:a"}, "", "database is down", 1)

	_, err := f.client.Tally(context.Background(), []string{"a"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "database is down")
}

func TestClient_TallyRefusesABadProjectWithNoCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	_, err := f.client.Tally(context.Background(), []string{"a", "Bad Name"})

	require.Error(t, err)
	assert.Empty(t, f.shim.Calls())
}

var readyPieces = []api.Piece{{ID: "ut-1", Project: "alpha"}, {ID: "ut-2", Project: "alpha"}, {ID: "ut-3", Project: "beta"}}

func TestClient_ListScopedReadyAsksEveryPieceAtOnceAndKeepsTheIdOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.Rendezvous(3, 10*time.Second)
	for _, id := range []string{"ut-1", "ut-2", "ut-3"} {
		f.shim.ReplyWhen([]string{"ready", "--parent", id}, array(listed(id+".1", "task", []string{"project:x"})), "", 0)
	}

	got, err := f.client.ListScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: readyPieces, Kind: work.ListReady})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1", "ut-2.1", "ut-3.1"}, idsOf(got))
	assert.Equal(t, 3, f.shim.MaxOverlap())
}

func TestClient_ListScopedReadyCapsAtAHundredWhenAssembling(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	for p, id := range []string{"ut-1", "ut-2", "ut-3"} {
		var items []string
		for i := range 60 {
			items = append(items, listed(fmt.Sprintf("%s.%03d", id, i), "task", []string{"project:x"}))
		}
		_ = p
		f.shim.ReplyWhen([]string{"ready", "--parent", id}, array(items...), "", 0)
	}

	got, err := f.client.ListScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: readyPieces, Kind: work.ListReady})

	require.NoError(t, err)
	require.Len(t, got, 100)
	assert.Equal(t, "ut-1.000", got[0].ID)
	assert.Equal(t, "ut-2.039", got[99].ID)
}

func TestClient_ListScopedBlockedAsksEveryProjectAtOnceInNameOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.Rendezvous(2, 10*time.Second)
	f.shim.ReplyWhen([]string{"blocked", "-l", "project:alpha"}, array(listed("ut-1.1", "task", []string{"project:alpha"})), "", 0)
	f.shim.ReplyWhen([]string{"blocked", "-l", "project:beta"}, array(listed("ut-3.1", "task", []string{"project:beta"}), listed("ut-9.1", "task", []string{"project:beta"})), "", 0)

	got, err := f.client.ListScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: readyPieces, Kind: work.ListBlocked})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1", "ut-3.1"}, idsOf(got))
	assert.Equal(t, 2, f.shim.MaxOverlap())
}

func TestClient_ListScopedBlockedReturnsTheErrorOfAFailingProject(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyWhen([]string{"blocked", "-l", "project:beta"}, "", "database is down", 1)
	f.shim.ReplyWhen([]string{"blocked", "-l", "project:alpha"}, "[]", "", 0)

	_, err := f.client.ListScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: readyPieces, Kind: work.ListBlocked})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "database is down")
}
