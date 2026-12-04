package work_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/work"
)

func listed(id, typ string, labels []string, after ...string) string {
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = fmt.Sprintf("%q", l)
	}
	deps := make([]string, len(after))
	for i, a := range after {
		deps[i] = fmt.Sprintf(`{"depends_on_id":%q,"type":"blocks","status":"open"}`, a)
	}
	return fmt.Sprintf(`{"id":%q,"title":"T %s","status":"open","issue_type":%q,"labels":[%s],"dependencies":[%s]}`, id, id, typ, strings.Join(quoted, ","), strings.Join(deps, ","))
}

func array(entries ...string) string { return "[" + strings.Join(entries, ",") + "]" }

func idsOf(items []work.Item) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func subcommands(f *fixture) []string {
	var out []string
	for _, c := range f.shim.Calls() {
		out = append(out, c.Args[len(f.prefix())])
	}
	return out
}

var wholeOpenSet = array(
	listed("ut-1", "epic", []string{"project:alpha"}),
	listed("ut-1.1", "task", []string{"project:alpha", "area:x"}),
	listed("ut-1.2", "task", []string{"project:alpha"}, "ut-1.1", "ut-g1", "ut-9.1", "ut-0.1"),
	listed("ut-2", "epic", []string{"project:beta"}),
	listed("ut-9.1", "task", []string{"project:beta"}),
	listed("ut-g1", "gate", nil),
)

func TestClient_ListOpenIsOneListCallWithTheGatesAndNoShow(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", wholeOpenSet, "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{Project: "alpha"})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1", "ut-1.1", "ut-1.2"}, idsOf(got.Items))
	assert.Equal(t, []string{"ut-9.1", "ut-g1"}, idsOf(got.WaitingOn))
	require.Len(t, f.shim.Calls(), 1)
	assert.Equal(t, append(f.prefix(), "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly"), f.shim.Calls()[0].Args)
}

func TestClient_ListOpenWaitingOnIsWhatTheTwoCallWayFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyWhen([]string{"list", "--json", "--limit", "2000"}, wholeOpenSet, "", 0)
	one, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{Project: "alpha"})
	require.NoError(t, err)

	g := newFixture(t, time.Minute)
	g.shim.ReplyFor("list", array(
		listed("ut-1", "epic", []string{"project:alpha"}),
		listed("ut-1.1", "task", []string{"project:alpha", "area:x"}),
		listed("ut-1.2", "task", []string{"project:alpha"}, "ut-1.1", "ut-g1", "ut-9.1", "ut-0.1"),
	), "", 0)
	g.shim.ReplyFor("show", array(listed("ut-9.1", "task", []string{"project:beta"}), listed("ut-g1", "gate", nil)), "", 0)
	list, err := g.client.List(context.Background(), "owner", work.ListOptions{Project: "alpha"})
	require.NoError(t, err)
	waiting, err := g.client.OpenItems(context.Background(), "owner", work.WaitingIDs(list))
	require.NoError(t, err)

	assert.Equal(t, idsOf(list), idsOf(one.Items))
	assert.Equal(t, idsOf(waiting), idsOf(one.WaitingOn))
}

func TestClient_ListOpenKeepsOnlyItemsWithEveryProjectAndTagLabel(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", wholeOpenSet, "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{Project: "alpha", Tags: []string{"area:x"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1"}, idsOf(got.Items))

	got, err = f.client.ListOpen(context.Background(), "owner", work.ListOptions{Tags: []string{"area:x", "missing"}})
	require.NoError(t, err)
	assert.Empty(t, got.Items)
	assert.Empty(t, got.WaitingOn)
}

func TestClient_ListOpenDropsGatesFromTheItemsButNotFromWaitingOn(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", wholeOpenSet, "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{})

	require.NoError(t, err)
	assert.NotContains(t, idsOf(got.Items), "ut-g1")
	assert.Equal(t, []string{"ut-g1"}, idsOf(got.WaitingOn))
}

func TestClient_ListOpenStopsAtOneHundredInBdsOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	var set []string
	var want []string
	for i := range 130 {
		id := fmt.Sprintf("ut-%03d", i)
		set = append(set, listed(id, "epic", []string{"project:alpha"}))
		if i == 3 {
			set = append(set, listed("ut-g1", "gate", nil))
		}
		if i < api.WorkListLimit {
			want = append(want, id)
		}
	}
	f.shim.ReplyFor("list", array(set...), "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{})

	require.NoError(t, err)
	assert.Equal(t, want, idsOf(got.Items))
}

func TestClient_ListOpenFallsBackToTheTwoCallsWhenTheAnswerIsFull(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	full := make([]string, 2000)
	for i := range full {
		full[i] = listed(fmt.Sprintf("ut-%04d", i), "epic", []string{"project:other"})
	}
	f.shim.ReplyWhen([]string{"list", "--json", "--limit", "2000"}, array(full...), "", 0)
	f.shim.ReplyWhen([]string{"list", "--json", "--limit", "100"}, array(listed("ut-a.1", "task", []string{"project:alpha"}, "ut-a.0")), "", 0)
	f.shim.ReplyFor("show", array(listed("ut-a.0", "task", []string{"project:alpha"})), "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{Project: "alpha"})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-a.1"}, idsOf(got.Items))
	assert.Equal(t, []string{"ut-a.0"}, idsOf(got.WaitingOn))
	assert.Equal(t, []string{"list", "list", "show"}, subcommands(f))
}

func TestClient_ListOpenRefusesABadProjectOrTagWithNoCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	_, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{Project: "Bad Name"})
	require.ErrorIs(t, err, work.ErrInvalid)
	_, err = f.client.ListOpen(context.Background(), "owner", work.ListOptions{Tags: []string{"bad tag"}})
	require.ErrorIs(t, err, work.ErrInvalid)

	assert.Empty(t, f.shim.Calls())
}

var scopedPieces = []api.Piece{{ID: "ut-1", Project: "alpha"}, {ID: "ut-2", Project: "beta"}}

func TestClient_ListOpenScopedReadsTheOneOpenSetAndFiltersByProjectAndScope(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(
		listed("ut-2", "epic", []string{"project:beta"}),
		listed("ut-1", "epic", []string{"project:alpha"}),
		listed("ut-1.1", "task", []string{"project:alpha", "area:x"}),
		listed("ut-1.2", "task", []string{"project:alpha"}, "ut-1.1", "ut-9.1"),
		listed("ut-3", "epic", []string{"project:alpha"}),
		listed("ut-9.1", "task", []string{"project:gamma"}),
		listed("ut-g1", "gate", nil),
	), "", 0)

	got, err := f.client.ListOpenScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: scopedPieces})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1", "ut-1.1", "ut-1.2", "ut-2"}, idsOf(got.Items))
	assert.Equal(t, []string{"ut-9.1"}, idsOf(got.WaitingOn))
	require.Len(t, f.shim.Calls(), 1)
	assert.Equal(t, []string{"--actor", "ws-a.impl", "-C", f.work.Dir, "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly"}, f.shim.Calls()[0].Args)
}

func TestClient_ListOpenScopedNarrowsToAProjectAndAllTags(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(
		listed("ut-1.1", "task", []string{"project:alpha", "area:x"}),
		listed("ut-1.2", "task", []string{"project:alpha"}),
		listed("ut-2.1", "task", []string{"project:beta", "area:x"}),
	), "", 0)

	got, err := f.client.ListOpenScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: scopedPieces, Project: "alpha", Tags: []string{"area:x"}})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1"}, idsOf(got.Items))
}

func TestClient_ListOpenScopedFallsBackToOneListPerProjectWhenTheAnswerIsFull(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	full := make([]string, 2000)
	for i := range full {
		full[i] = listed(fmt.Sprintf("ut-%04d", i), "epic", []string{"project:other"})
	}
	f.shim.ReplyWhen([]string{"list", "--json", "--limit", "2000"}, array(full...), "", 0)
	f.shim.ReplyWhen([]string{"list", "--json", "--limit", "0", "-l", "project:alpha"}, array(listed("ut-1.1", "task", []string{"project:alpha"})), "", 0)
	f.shim.ReplyWhen([]string{"list", "--json", "--limit", "0", "-l", "project:beta"}, "[]", "", 0)

	got, err := f.client.ListOpenScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: scopedPieces})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1"}, idsOf(got.Items))
	assert.Equal(t, []string{"list", "list", "list"}, subcommands(f))
}

func TestClient_ListOpenAsksForTheOpenStatusesIncludingPinned(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", "[]", "", 0)

	_, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{})

	require.NoError(t, err)
	require.Len(t, f.shim.Calls(), 1)
	assert.Contains(t, strings.Join(f.shim.Calls()[0].Args, " "), "--status open,in_progress,blocked,deferred,pinned,hooked")
}

func pinned(id string, labels ...string) string {
	return strings.Replace(listed(id, "task", labels), `"status":"open"`, `"status":"pinned"`, 1)
}

func TestClient_ListOpenCountsAPinnedDependencyAsWaitingOnButDoesNotListIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(
		listed("ut-1.1", "task", []string{"project:alpha"}, "ut-9.1"),
		pinned("ut-9.1", "project:beta"),
	), "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1"}, idsOf(got.Items))
	assert.Equal(t, []string{"ut-9.1"}, idsOf(got.WaitingOn))
	assert.Equal(t, "pinned", got.WaitingOn[0].Status)
}

func TestClient_ListOpenKeepsPinnedItemsOutOfTheCapAndTheItems(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	set := []string{pinned("ut-0.1", "project:alpha")}
	for i := range 101 {
		set = append(set, listed(fmt.Sprintf("ut-1.%03d", i), "task", []string{"project:alpha"}))
	}
	f.shim.ReplyFor("list", array(set...), "", 0)

	got, err := f.client.ListOpen(context.Background(), "owner", work.ListOptions{Project: "alpha"})

	require.NoError(t, err)
	require.Len(t, got.Items, 100)
	assert.Equal(t, "ut-1.000", got.Items[0].ID)
}

func TestClient_ListOpenScopedCountsAPinnedDependencyAsWaitingOnButDoesNotListIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", array(
		listed("ut-1.1", "task", []string{"project:alpha"}, "ut-1.2"),
		pinned("ut-1.2", "project:alpha"),
	), "", 0)

	got, err := f.client.ListOpenScoped(context.Background(), "ws-a.impl", work.ScopedOptions{Pieces: scopedPieces})

	require.NoError(t, err)
	assert.Equal(t, []string{"ut-1.1"}, idsOf(got.Items))
	assert.Equal(t, []string{"ut-1.2"}, idsOf(got.WaitingOn))
}
