package work_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

func (f *fixture) args() [][]string {
	var out [][]string
	for _, c := range f.shim.Calls() {
		out = append(out, c.Args[len(f.prefix()):])
	}
	return out
}

func TestClient_RetitleRunsUpdateTitleWithTheTitleAttached(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	err := f.client.Retitle(context.Background(), "owner", "t-1", "-x leading")

	require.NoError(t, err)
	assert.Equal(t, [][]string{{"update", "t-1", "--title=-x leading"}}, f.args())
}

func TestClient_RetitleRefusesABadIDOrTitleWithoutACall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	assert.Error(t, f.client.Retitle(context.Background(), "owner", "bad id", "T"))
	assert.Error(t, f.client.Retitle(context.Background(), "owner", "t-1", ""))
	assert.Error(t, f.client.Retitle(context.Background(), "owner", "t-1", "a\nb"))
	assert.Empty(t, f.args())
}

func TestClient_EditNoteWritesAllTheNotesBack(t *testing.T) {
	t.Parallel()
	one, none := "changed", (*string)(nil)
	show := `[{"id":"t-1","title":"A","status":"open","issue_type":"task","notes":"a\nb\nc"}]`
	read := []string{"show", "t-1", "--json", "--readonly"}
	tests := map[string]struct {
		n    int
		text *string
		want []string
	}{
		"edit the middle":  {2, &one, []string{"update", "t-1", "--notes=a\nchanged\nc"}},
		"remove the last":  {3, none, []string{"update", "t-1", "--notes=a\nb"}},
		"remove the first": {1, none, []string{"update", "t-1", "--notes=b\nc"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)
			f.shim.ReplyFor("show", show, "", 0)

			require.NoError(t, f.client.EditNote(context.Background(), "owner", "t-1", tc.n, tc.text))

			assert.Equal(t, [][]string{read, tc.want}, f.args())
		})
	}
}

func TestClient_EditNoteRefusesANumberWithNoNoteAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1","title":"A","status":"open","issue_type":"task","notes":"a\nb"}]`, "", 0)
	text := "x"

	for _, n := range []int{0, 3, -1} {
		err := f.client.EditNote(context.Background(), "owner", "t-1", n, &text)
		require.ErrorIs(t, err, work.ErrInvalid)
		assert.Contains(t, err.Error(), "has 2 notes")
	}
	assert.Error(t, f.client.EditNote(context.Background(), "owner", "t-1", 1, new(string)))
	for _, a := range f.args() {
		assert.Equal(t, "show", a[0])
	}
}

func TestClient_CloseWithForceChecksTheTypeAndPassesForce(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1.1","title":"A","status":"in_progress","issue_type":"task","assignee":"ws.impl"}]`, "", 0)

	err := f.client.Close(context.Background(), "owner", "t-1.1", "cancelled", true)

	require.NoError(t, err)
	assert.Equal(t, [][]string{{"show", "t-1.1", "--json", "--readonly"}, {"close", "t-1.1", "--force", "--reason=cancelled"}}, f.args())
}

func TestClient_CloseWithoutForceNeverReadsOrForces(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	err := f.client.Close(context.Background(), "owner", "t-1.1", "", false)

	require.NoError(t, err)
	assert.Equal(t, [][]string{{"close", "t-1.1"}}, f.args())
}

func TestClient_CloseWithForceRefusesAGoal(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1","title":"A","status":"open","issue_type":"epic"}]`, "", 0)

	err := f.client.Close(context.Background(), "owner", "t-1", "", true)

	assert.ErrorIs(t, err, work.ErrInvalid)
	assert.Equal(t, [][]string{{"show", "t-1", "--json", "--readonly"}}, f.args())
}

func TestClient_AddAfterAddsOneDependencyPerIDToATask(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task"}]`, "", 0)

	err := f.client.AddAfter(context.Background(), "owner", "t-1.1", []string{"t-2", "t-3"})

	require.NoError(t, err)
	assert.Equal(t, [][]string{{"show", "t-1.1", "--json", "--readonly"}, {"dep", "add", "t-1.1", "t-2"}, {"dep", "add", "t-1.1", "t-3"}}, f.args())
}

func TestClient_AddAfterRefusesAGateAndBadIDsWithoutAChange(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1","title":"A","status":"open","issue_type":"gate"}]`, "", 0)

	assert.ErrorIs(t, f.client.AddAfter(context.Background(), "owner", "t-1", []string{"t-2"}), work.ErrInvalid)
	assert.Error(t, f.client.AddAfter(context.Background(), "owner", "t-1.1", []string{"-x"}))
	assert.Error(t, f.client.AddAfter(context.Background(), "owner", "t-1.1", nil))
	assert.Equal(t, [][]string{{"show", "t-1", "--json", "--readonly"}}, f.args())
}

func TestClient_RemoveAfterRunsDepRmAndAMissingDependencyIsBdsSuccess(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	err := f.client.RemoveAfter(context.Background(), "owner", "t-1.1", "t-9")

	require.NoError(t, err)
	assert.Equal(t, [][]string{{"dep", "rm", "t-1.1", "t-9"}}, f.args())
}
