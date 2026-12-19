package work_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

const briefFixture = `[{"id":"ut-2lx.1","status":"in_progress","assignee":"ws-a.designer","labels":["project:alpha","role:designer"]},{"id":"ut-2lx.2","status":"in_progress","assignee":"ws-a.designer","labels":["project:alpha","ready-to-merge","role:designer","stuck"]},{"id":"ut-36w.1","status":"in_progress","assignee":"ws-b.designer","labels":["project:other"]}]`

func TestClaims_InProgressAllAndHeldByRunReadOnlyListsAsOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.Reply(briefFixture, "", 0)

	all, err := f.client.InProgressAll(context.Background())
	require.NoError(t, err)
	held, err := f.client.HeldBy(context.Background(), "ws-a.designer")
	require.NoError(t, err)

	require.Len(t, all, 3)
	assert.Equal(t, "ut-2lx.2", all[1].ID)
	assert.Equal(t, "in_progress", all[1].Status)
	assert.Equal(t, "ws-a.designer", all[1].Assignee)
	assert.Equal(t, []string{"project:alpha", "ready-to-merge", "role:designer", "stuck"}, all[1].Labels)
	assert.True(t, all[1].HasTag(work.TagStuck))
	assert.False(t, all[0].HasTag(work.TagStuck))
	assert.Len(t, held, 3)
	calls := f.shim.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, append(f.prefix(), "list", "--status", "in_progress", "--json", "--limit", "0", "--brief", "--readonly"), calls[0].Args)
	assert.Equal(t, append(f.prefix(), "list", "--status", "in_progress", "--assignee", "ws-a.designer", "--json", "--limit", "0", "--brief", "--readonly"), calls[1].Args)
}

func TestClaims_HeldByRefusesAnAssigneeThatCouldBeAFlag(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	for _, bad := range []string{"", "-x", "a b"} {
		_, err := f.client.HeldBy(context.Background(), bad)
		assert.ErrorIs(t, err, work.ErrInvalid, bad)
	}
	assert.Empty(t, f.shim.Calls())
}

func TestClaims_ReadyToMergeListsByTheTagWithNoStatus(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.Reply(`[{"id":"ut-2lx.3","status":"open","labels":["ready-to-merge"]}]`, "", 0)

	items, err := f.client.ReadyToMerge(context.Background())

	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "ut-2lx.3", items[0].ID)
	assert.Equal(t, [][]string{append(f.prefix(), "list", "-l", "ready-to-merge", "--json", "--limit", "0", "--brief", "--readonly")}, argsOf(f))
}

func argsOf(f *fixture) [][]string {
	var out [][]string
	for _, c := range f.shim.Calls() {
		out = append(out, c.Args)
	}
	return out
}

func TestClaims_ListsThatFailOrAreNotJSONAreErrors(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.Reply("", "boom", 1)
	_, err := f.client.InProgressAll(context.Background())
	assert.ErrorContains(t, err, "boom")

	f.shim.Reply("garbage", "", 0)
	_, err = f.client.ReadyToMerge(context.Background())
	assert.ErrorContains(t, err, "not a list of items")
}

func TestClaims_MarkStuckTagsThenNotesAsOwnerNeverTouchingTheClaim(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	require.NoError(t, f.client.MarkStuck(context.Background(), "ut-2lx.1", "stuck: no progress on the pane for 5m0s (agent a1)"))

	assert.Equal(t, [][]string{
		append(f.prefix(), "label", "add", "ut-2lx.1", "stuck"),
		append(f.prefix(), "note", "ut-2lx.1", "--", "stuck: no progress on the pane for 5m0s (agent a1)"),
	}, argsOf(f))
}

func TestClaims_MarkStuckStopsAtAFailedTag(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("label", "", "no", 1)

	err := f.client.MarkStuck(context.Background(), "ut-2lx.1", "stuck: x")

	require.Error(t, err)
	assert.Len(t, f.shim.Calls(), 1)
}

func TestClaims_ReleaseUnclaimsAsTheAssigneeAndClearsStuckOnlyWhenItIsThere(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	require.NoError(t, f.client.Release(context.Background(), work.Item{ID: "ut-2lx.1", Assignee: "ws-a.designer", Labels: []string{"project:alpha"}}))
	require.NoError(t, f.client.Release(context.Background(), work.Item{ID: "ut-2lx.2", Assignee: "ws-a.reviewer", Labels: []string{"project:alpha", "stuck"}}))

	assert.Equal(t, [][]string{
		{"--actor", "ws-a.designer", "-C", f.work.Dir, "unclaim", "ut-2lx.1"},
		{"--actor", "ws-a.reviewer", "-C", f.work.Dir, "unclaim", "ut-2lx.2"},
		append(f.prefix(), "label", "remove", "ut-2lx.2", "stuck"),
	}, argsOf(f))
}

func TestClaims_ReleaseThatIsRefusedLeavesTheTagAndFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("unclaim", "", "not the holder", 1)

	err := f.client.Release(context.Background(), work.Item{ID: "ut-2lx.2", Assignee: "ws-a.reviewer", Labels: []string{"stuck"}})

	require.ErrorContains(t, err, "not the holder")
	assert.Len(t, f.shim.Calls(), 1)
}

func TestClaims_ReleaseOfAnItemNobodyHoldsMakesNoCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	err := f.client.Release(context.Background(), work.Item{ID: "ut-2lx.2"})

	assert.ErrorIs(t, err, work.ErrInvalid)
	assert.Empty(t, f.shim.Calls())
}
