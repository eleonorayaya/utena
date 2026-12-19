package work_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/work"
)

const (
	byStatus = `{"groups":[{"count":1,"group":"closed"},{"count":1,"group":"in_progress"},{"count":3,"group":"open"}],"schema_version":1,"total":5}`
	tasksBy  = `{"groups":[{"count":1,"group":"closed"},{"count":1,"group":"in_progress"},{"count":2,"group":"open"}],"schema_version":1,"total":4}`
	empty    = `{"groups":[],"schema_version":1,"total":0}`
)

type fixture struct {
	shim   *bd.Shim
	client *work.Client
	work   config.Work
}

func newFixture(t *testing.T, timeout time.Duration) *fixture {
	t.Helper()
	shim := bd.NewShim(t)
	w := config.Work{Dir: t.TempDir(), SharedDir: t.TempDir(), Port: 34567}
	require.NoError(t, os.MkdirAll(filepath.Join(w.Dir, ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(w.Dir, ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
	x, err := bd.NewExec(shim.Path(), w, []string{"PATH=" + os.Getenv("PATH")}, nil)
	require.NoError(t, err)
	return &fixture{shim: shim, client: work.NewClient(x, timeout).WithGoalIDs(counter("g")), work: w}
}

func (f *fixture) prefix() []string { return []string{"--actor", "owner", "-C", f.work.Dir} }

func (f *fixture) reply(count, ready, blocked string) {
	f.shim.ReplyFor("count", count, "", 0)
	f.shim.ReplyFor("ready", ready, "", 0)
	f.shim.ReplyFor("blocked", blocked, "", 0)
}

func TestClient_CountsRunsThreeReadOnlyCallsAsOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.reply(tasksBy, `[{"id":"ut-1.1","issue_type":"task"}]`, `[{"id":"ut-1.2","issue_type":"task"}]`)

	open, ready, blocked, err := counts(f.client, "alpha")

	require.NoError(t, err)
	assert.Equal(t, []int{3, 1, 1}, []int{open, ready, blocked})
	calls := f.shim.Calls()
	require.Len(t, calls, 3)
	var got [][]string
	for _, call := range calls {
		got = append(got, call.Args)
	}
	assert.ElementsMatch(t, [][]string{
		append(f.prefix(), "count", "-l", "project:alpha", "-t", "task", "--by-status", "--json", "--readonly"),
		append(f.prefix(), "ready", "-l", "project:alpha", "-t", "task", "--json", "--limit", "0", "--brief", "--readonly"),
		append(f.prefix(), "blocked", "-l", "project:alpha", "--json", "--readonly"),
	}, got)
}

func TestClient_CountsOfDifferentShapes(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		count, ready, blocked string
		want                  [3]int
	}{
		"a closed group is not open": {
			count: `{"groups":[{"count":4,"group":"closed"}],"total":4}`, ready: `[]`, blocked: `[]`, want: [3]int{0, 0, 0},
		},
		"an unknown project is zero": {count: empty, ready: `[]`, blocked: `[]`, want: [3]int{0, 0, 0}},
		"every group but closed is open": {
			count: `{"groups":[{"count":2,"group":"open"},{"count":1,"group":"in_progress"},{"count":1,"group":"blocked"},{"count":9,"group":"closed"}],"total":13}`,
			ready: `[{"issue_type":"task"},{"issue_type":"task"}]`, blocked: `[]`, want: [3]int{4, 2, 0},
		},
		"a blocked epic is not counted as blocked": {
			count: tasksBy, ready: `[]`,
			blocked: `[{"id":"a","issue_type":"epic"},{"id":"b","issue_type":"task"},{"id":"c","issue_type":"bug"}]`,
			want:    [3]int{3, 0, 1},
		},
		"more than a hundred ready tasks": {
			count: tasksBy, ready: "[" + repeat(`{"issue_type":"task"},`, 149) + `{"issue_type":"task"}]`, blocked: `[]`, want: [3]int{3, 150, 0},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)
			f.reply(tc.count, tc.ready, tc.blocked)

			open, ready, blocked, err := counts(f.client, "alpha")

			require.NoError(t, err)
			assert.Equal(t, tc.want, [3]int{open, ready, blocked})
		})
	}
}

func counts(c *work.Client, project string) (open, ready, blocked int, err error) {
	got, err := c.Tally(context.Background(), []string{project})
	if err != nil {
		return 0, 0, 0, err
	}
	return got[0].Open, got[0].Ready, got[0].Blocked, nil
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func TestClient_OutputThatIsNotTheExpectedJSONIsAnError(t *testing.T) {
	t.Parallel()
	good := map[string]string{"count": tasksBy, "ready": `[]`, "blocked": `[]`}
	bad := map[string][]string{
		"count":   {"", "not json", `[]`, `{}`, `{"groups":null}`, `{"groups":[{"count":-1,"group":"open"}]}`},
		"ready":   {"", "not json", `{}`, "null"},
		"blocked": {"", "not json", `{"x":1}`, "null"},
	}
	for sub, outputs := range bad {
		for _, out := range outputs {
			f := newFixture(t, time.Minute)
			for name, reply := range good {
				if name == sub {
					reply = out
				}
				f.shim.ReplyFor(name, reply, "", 0)
			}

			_, _, _, err := counts(f.client, "alpha")

			assert.Error(t, err, "%s: %q", sub, out)
		}
	}
}

func TestClient_ABdExitIsAnError(t *testing.T) {
	t.Parallel()
	for _, sub := range []string{"count", "ready", "blocked"} {
		f := newFixture(t, time.Minute)
		f.reply(tasksBy, `[]`, `[]`)
		f.shim.ReplyFor(sub, "", "database is down", 1)

		_, _, _, err := counts(f.client, "alpha")

		require.Error(t, err, sub)
		var exitErr *bd.ExitError
		require.True(t, errors.As(err, &exitErr), "%s: %v", sub, err)
		assert.Equal(t, "database is down", exitErr.Stderr)
	}
}

func TestClient_ACallThatNeverEndsStopsAtTheTimeout(t *testing.T) {
	t.Parallel()
	f := newFixture(t, 300*time.Millisecond)
	f.shim.BlockUntilKilled()
	start := time.Now()

	_, err := f.client.LiveItems(context.Background(), "alpha")

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 10*time.Second)
	_, _, _, err = counts(f.client, "alpha")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestClient_LiveItemsCountsEveryItemButClosedGoalsIncluded(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("count", byStatus, "", 0)

	n, err := f.client.LiveItems(context.Background(), "alpha")

	require.NoError(t, err)
	assert.Equal(t, 4, n)
	calls := f.shim.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, append(f.prefix(), "count", "-l", "project:alpha", "--by-status", "--json", "--readonly"), calls[0].Args)
}

func TestClient_LiveItemsOfAnUnknownProjectIsZero(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("count", empty, "", 0)

	n, err := f.client.LiveItems(context.Background(), "nosuch")

	require.NoError(t, err)
	assert.Zero(t, n)
}

func TestClient_AProjectNameThatCouldBeAFlagIsRefusedWithoutACall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	for _, name := range []string{"", "-x", "A", "a b", "a,b", "a:b"} {
		_, err := f.client.LiveItems(context.Background(), name)
		assert.Error(t, err, name)
		_, _, _, err = counts(f.client, name)
		assert.Error(t, err, name)
	}

	assert.Empty(t, f.shim.Calls())
}

func TestClient_NoCallWrites(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.reply(tasksBy, `[]`, `[]`)

	_, _, _, err := counts(f.client, "alpha")
	require.NoError(t, err)
	_, err = f.client.LiveItems(context.Background(), "alpha")
	require.NoError(t, err)

	for _, call := range f.shim.Calls() {
		assert.Equal(t, "--readonly", call.Args[len(call.Args)-1])
		assert.Equal(t, "owner", call.Args[1])
	}
}

func TestClient_ShowReadsTheCloseReasonBdPrints(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-7dv","title":"scratch item","status":"closed","priority":2,"issue_type":"task","created_at":"2026-12-04T09:55:52Z","closed_at":"2026-12-04T09:55:56Z","close_reason":"done: fixed it","dependency_count":0,"dependent_count":0,"comment_count":0}]`, "", 0)

	item, err := f.client.Show(context.Background(), "owner", "t-7dv")

	require.NoError(t, err)
	assert.Equal(t, "done: fixed it", item.CloseReason)
	assert.Equal(t, "done: fixed it", item.API().CloseReason)
}

func TestClient_ShowReadsTheTimesBdPrints(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1","title":"closed one","status":"closed","issue_type":"task","created_at":"2026-12-04T09:55:52Z","updated_at":"2026-12-04T09:55:56.060428Z","closed_at":"2026-12-04T09:55:56.060428Z"}]`, "", 0)
	f.shim.ReplyFor("list", `[{"id":"t-2","title":"open one","status":"open","issue_type":"task","created_at":"2026-12-04T09:55:52Z","updated_at":"2026-12-04T09:56:00Z"}]`, "", 0)

	closed, err := f.client.Show(context.Background(), "owner", "t-1")
	require.NoError(t, err)
	listed, err := f.client.List(context.Background(), "owner", work.ListOptions{})
	require.NoError(t, err)

	require.Len(t, listed, 1)
	require.NotNil(t, closed.CreatedAt)
	assert.Equal(t, time.Date(2026, 12, 4, 9, 55, 52, 0, time.UTC), *closed.CreatedAt)
	assert.Equal(t, time.Date(2026, 12, 4, 9, 55, 56, 60428000, time.UTC), *closed.ClosedAt)
	assert.Equal(t, closed.ClosedAt, closed.API().ClosedAt)
	assert.Equal(t, closed.UpdatedAt, closed.API().UpdatedAt)
	assert.NotNil(t, listed[0].CreatedAt)
	assert.Nil(t, listed[0].ClosedAt)
	assert.Nil(t, listed[0].API().ClosedAt)
}
