package work_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

const (
	pausedTask = `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task","labels":["project:alpha"],"dependencies":[{"id":"t-g9","dependency_type":"blocks","status":"open"}]}]`
	pauseGate  = `[{"id":"t-g9","title":"waiting for the vendor","status":"open","issue_type":"gate","await_type":"pause"}]`
	humanGate  = `[{"id":"t-g9","title":"ask","status":"open","issue_type":"gate","await_type":"human"}]`
	goalJSON   = `[{"id":"t-1","title":"G","status":"open","issue_type":"epic","labels":["project:alpha"]}]`
)

func TestClient_PauseMakesOnePauseGateThatBlocksTheItem(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)
	f.shim.ReplyFor("gate", `{"id":"t-g9","issue_type":"gate","await_type":"pause"}`, "", 0)

	id, err := f.client.Pause(context.Background(), "owner", "t-1.1", "waiting for the vendor")

	require.NoError(t, err)
	assert.Equal(t, "t-g9", id)
	assert.Equal(t, [][]string{
		{"show", "t-1.1", "--json", "--readonly"},
		{"gate", "create", "--type", "pause", "--blocks", "t-1.1", "--title=waiting for the vendor", "--json"},
	}, f.args())
}

func TestClient_PauseWorksOnAGoal(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", goalJSON, "", 0)
	f.shim.ReplyFor("gate", `{"id":"t-g8"}`, "", 0)

	id, err := f.client.Pause(context.Background(), "owner", "t-1", "freeze")

	require.NoError(t, err)
	assert.Equal(t, "t-g8", id)
	assert.Equal(t, []string{"gate", "create", "--type", "pause", "--blocks", "t-1", "--title=freeze", "--json"}, f.args()[1])
}

func TestClient_AnItemIsPausedOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", pausedTask, "", 0)
	f.shim.ReplyWhen([]string{"show", "t-g9"}, pauseGate, "", 0)

	_, err := f.client.Pause(context.Background(), "owner", "t-1.1", "again")

	var rule *work.RuleError
	require.ErrorAs(t, err, &rule)
	assert.Contains(t, rule.Msg, "already paused (t-g9)")
	for _, a := range f.args() {
		assert.NotEqual(t, "gate", a[0], "no gate is made")
	}
}

func TestClient_AHumanWaitDoesNotCountAsAPause(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", pausedTask, "", 0)
	f.shim.ReplyWhen([]string{"show", "t-g9"}, humanGate, "", 0)
	f.shim.ReplyFor("gate", `{"id":"t-g10"}`, "", 0)

	id, err := f.client.Pause(context.Background(), "owner", "t-1.1", "also paused")

	require.NoError(t, err)
	assert.Equal(t, "t-g10", id)
}

func TestClient_PauseRefusals(t *testing.T) {
	t.Parallel()
	closed := `[{"id":"t-1.1","title":"A","status":"closed","issue_type":"task"}]`
	gate := `[{"id":"t-g9","title":"A","status":"open","issue_type":"gate","await_type":"human"}]`
	tests := map[string]struct {
		id, text, show string
		call           bool
	}{
		"a bad id":      {"bad id", "x", taskJSON, false},
		"no text":       {"t-1.1", "", taskJSON, false},
		"a multi-line":  {"t-1.1", "a\nb", taskJSON, false},
		"a closed item": {"t-1.1", "x", closed, true},
		"a gate":        {"t-g9", "x", gate, true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)
			f.shim.ReplyFor("show", tc.show, "", 0)

			_, err := f.client.Pause(context.Background(), "owner", tc.id, tc.text)

			require.Error(t, err)
			for _, a := range f.args() {
				assert.NotEqual(t, "gate", a[0])
			}
			if !tc.call {
				assert.Empty(t, f.shim.Calls())
			}
		})
	}
}

func TestClient_ResumeClosesTheOpenPauseGatesOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	two := `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task","dependencies":[{"id":"t-g9","dependency_type":"blocks"},{"id":"t-g7","dependency_type":"blocks"},{"id":"t-g8","dependency_type":"blocks"}]}]`
	gates := `[{"id":"t-g7","title":"ask","status":"open","issue_type":"gate","await_type":"human"},{"id":"t-g8","title":"p2","status":"open","issue_type":"gate","await_type":"pause"},{"id":"t-g9","title":"p1","status":"open","issue_type":"gate","await_type":"pause"}]`
	f.shim.ReplyFor("show", two, "", 0)
	f.shim.ReplyWhen([]string{"show", "t-g9", "t-g7", "t-g8"}, gates, "", 0)

	err := f.client.Resume(context.Background(), "owner", "t-1.1", "the vendor answered")

	require.NoError(t, err)
	var closes [][]string
	for _, a := range f.args() {
		if a[0] == "close" {
			closes = append(closes, a)
		}
	}
	assert.Equal(t, [][]string{{"close", "t-g8", "--reason=the vendor answered"}, {"close", "t-g9", "--reason=the vendor answered"}}, closes)
}

func TestClient_ResumeOfAnItemThatIsNotPausedIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)

	err := f.client.Resume(context.Background(), "owner", "t-1.1", "")

	var rule *work.RuleError
	require.ErrorAs(t, err, &rule)
	assert.Equal(t, "t-1.1 is not paused", rule.Msg)
	assert.Len(t, f.args(), 1)
}
