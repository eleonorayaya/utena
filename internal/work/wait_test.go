package work_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

const (
	taskJSON = `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task"}]`
	gateJSON = `{"id":"t-g1","issue_type":"gate","await_type":"human","await_id":"https://example.test/1"}`
)

func TestClient_NewWaitReadsTheTaskThenMakesAHumanGateAndReturnsItsID(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)
	f.shim.ReplyFor("gate", gateJSON, "", 0)

	id, err := f.client.NewWait(context.Background(), "owner", "t-1.1", "Legal review", "https://example.test/1", false)

	require.NoError(t, err)
	assert.Equal(t, "t-g1", id)
	assert.Equal(t, [][]string{
		{"show", "t-1.1", "--json", "--readonly"},
		{"gate", "create", "--type", "human", "--blocks", "t-1.1", "--title=Legal review", "--await-id=https://example.test/1", "--json"},
	}, f.args())
}

func TestClient_NewWaitWithNoLinkLeavesOutTheAwaitID(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)
	f.shim.ReplyFor("gate", gateJSON, "", 0)

	_, err := f.client.NewWait(context.Background(), "owner", "t-1.1", "-x waits", "", false)

	require.NoError(t, err)
	assert.Equal(t, []string{"gate", "create", "--type", "human", "--blocks", "t-1.1", "--title=-x waits", "--json"}, f.args()[1])
}

func TestClient_NewWaitRefusesBadInputWithoutACall(t *testing.T) {
	t.Parallel()
	tests := map[string][3]string{
		"a bad id":          {"bad id", "T", ""},
		"no text":           {"t-1.1", "", ""},
		"a multi-line":      {"t-1.1", "a\nb", ""},
		"a blank link":      {"t-1.1", "T", " "},
		"a multi-line link": {"t-1.1", "T", "a\nb"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)

			_, err := f.client.NewWait(context.Background(), "owner", tc[0], tc[1], tc[2], false)

			assert.ErrorIs(t, err, work.ErrInvalid)
			assert.Empty(t, f.args())
		})
	}
}

func TestClient_NewWaitRefusesAPieceBeforeMakingAGate(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1","title":"P","status":"open","issue_type":"epic"}]`, "", 0)

	_, err := f.client.NewWait(context.Background(), "owner", "t-1", "T", "", false)

	assert.ErrorIs(t, err, work.ErrInvalid)
	assert.Equal(t, [][]string{{"show", "t-1", "--json", "--readonly"}}, f.args())
}

func TestClient_NewWaitRefusesAReplyThatIsNotAGate(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)
	f.shim.ReplyFor("gate", "Created gate t-g1", "", 0)

	_, err := f.client.NewWait(context.Background(), "owner", "t-1.1", "T", "", false)

	assert.Error(t, err)
}

func TestClient_ShowCarriesAGatesKindAndLinkAndATaskHasNone(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", "["+gateJSON+"]", "", 0)

	gate, err := f.client.Show(context.Background(), "owner", "t-g1")

	require.NoError(t, err)
	assert.Equal(t, "human", gate.AwaitType)
	assert.Equal(t, "https://example.test/1", gate.AwaitID)
	got, err := json.Marshal(gate.API())
	require.NoError(t, err)
	assert.Contains(t, string(got), `"await_type":"human","await_id":"https://example.test/1"`)

	f.shim.ReplyFor("show", taskJSON, "", 0)
	task, err := f.client.Show(context.Background(), "owner", "t-1.1")
	require.NoError(t, err)
	got, err = json.Marshal(task.API())
	require.NoError(t, err)
	assert.NotContains(t, string(got), "await")
}
