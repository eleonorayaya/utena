package work_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

const (
	openSignOff   = `[{"id":"t-g1","issue_type":"gate","status":"open","labels":["sign-off"]}]`
	closedSignOff = `[{"id":"t-g1","issue_type":"gate","status":"closed","labels":["sign-off"],"metadata":{"signoff":{"answer":"changes","text":"fix it","by":"owner"}}}]`
)

func TestClient_NewWaitWithSignOffLabelsTheGate(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)
	f.shim.ReplyFor("gate", gateJSON, "", 0)
	f.shim.ReplyFor("label", "", "", 0)

	id, err := f.client.NewWait(context.Background(), "owner", "t-1.1", "OK?", "", true)

	require.NoError(t, err)
	assert.Equal(t, "t-g1", id)
	assert.Equal(t, []string{"label", "add", "t-g1", "sign-off"}, f.args()[2])
}

func TestClient_NewWaitWithSignOffNamesTheGateWhenTheLabelFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)
	f.shim.ReplyFor("gate", gateJSON, "", 0)
	f.shim.ReplyFor("label", "", "boom", 1)

	_, err := f.client.NewWait(context.Background(), "owner", "t-1.1", "OK?", "", true)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "utena work tag t-g1 sign-off")
}

func TestClient_AnswerWritesTheMetadataThenCloses(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", openSignOff, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("close", "", "", 0)

	err := f.client.Answer(context.Background(), "person:ann", "t-g1", "changes", "fix it")

	require.NoError(t, err)
	assert.Equal(t, [][]string{
		{"show", "t-g1", "--json", "--readonly"},
		{"update", "t-g1", "--metadata", `{"signoff":{"answer":"changes","text":"fix it","by":"person:ann"}}`},
		{"close", "t-g1", "--reason=changes: fix it"},
	}, f.args())
}

func TestClient_AnswerApprovedWithNoTextClosesWithTheBareAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", openSignOff, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("close", "", "", 0)

	require.NoError(t, f.client.Answer(context.Background(), "owner", "t-g1", "approved", ""))

	assert.Equal(t, []string{"close", "t-g1", "--reason=approved"}, f.args()[2])
}

func TestClient_AnswerRefusals(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		show, answer, text string
		invalid            bool
		calls              int
	}{
		"a bad answer":           {openSignOff, "yes", "", true, 0},
		"changes without text":   {openSignOff, "changes", "", true, 0},
		"rejected without text":  {openSignOff, "rejected", " ", true, 0},
		"a control character":    {openSignOff, "approved", "a\x1bb", true, 0},
		"a task":                 {taskJSON, "approved", "", false, 1},
		"a gate with no label":   {`[{"id":"t-g1","issue_type":"gate","status":"open"}]`, "approved", "", false, 1},
		"a task tagged sign-off": {`[{"id":"t-1.1","issue_type":"task","status":"open","labels":["sign-off"]}]`, "approved", "", false, 1},
		"an answered sign-off":   {closedSignOff, "approved", "", false, 1},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)
			f.shim.ReplyFor("show", tc.show, "", 0)

			err := f.client.Answer(context.Background(), "owner", "t-g1", tc.answer, tc.text)

			require.Error(t, err)
			if tc.invalid {
				assert.ErrorIs(t, err, work.ErrInvalid)
			}
			assert.Len(t, f.args(), tc.calls)
		})
	}
}

func TestClient_AnswerFailedCloseLeavesNoReportedAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", openSignOff, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("close", "", "boom", 1)

	require.Error(t, f.client.Answer(context.Background(), "owner", "t-g1", "approved", ""))

	f.shim.ReplyFor("show", `[{"id":"t-g1","issue_type":"gate","status":"open","labels":["sign-off"],"metadata":{"signoff":{"answer":"approved","by":"owner"}}}]`, "", 0)
	gate, err := f.client.Show(context.Background(), "owner", "t-g1")
	require.NoError(t, err)
	got, err := json.Marshal(gate.API())
	require.NoError(t, err)
	assert.NotContains(t, string(got), "answer")
}

func TestClient_ShowReportsTheAnswerOfAClosedSignOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", closedSignOff, "", 0)

	gate, err := f.client.Show(context.Background(), "owner", "t-g1")

	require.NoError(t, err)
	got, err := json.Marshal(gate.API())
	require.NoError(t, err)
	assert.Contains(t, string(got), `"answer":{"answer":"changes","text":"fix it","by":"owner"}`)
}

func TestClient_AnswerWithSeveralLinesKeepsTheFullTextInANoteAndClosesWithAShortReason(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", openSignOff, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("note", "", "", 0)
	f.shim.ReplyFor("close", "", "", 0)
	text := "Fix the intro.\n\nThen:\n- add the table\n- cut section 3"

	require.NoError(t, f.client.Answer(context.Background(), "person:ann", "t-g1", "changes", text))

	meta := `{"signoff":{"answer":"changes","text":"Fix the intro.\n\nThen:\n- add the table\n- cut section 3","by":"person:ann"}}`
	assert.Equal(t, [][]string{
		{"show", "t-g1", "--json", "--readonly"},
		{"update", "t-g1", "--metadata", meta},
		{"note", "t-g1", "--", "changes, by person:ann:\n" + text},
		{"close", "t-g1", "--reason=changes: Fix the intro. (full text in the notes)"},
	}, f.args())
}

func TestClient_AnswerWithALongLineIsCutToTheReasonLimitAndTheNoteHasItAll(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", openSignOff, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("note", "", "", 0)
	f.shim.ReplyFor("close", "", "", 0)
	text := strings.Repeat("word ", 400)

	require.NoError(t, f.client.Answer(context.Background(), "owner", "t-g1", "rejected", text))

	args := f.args()
	require.Len(t, args, 4)
	assert.Equal(t, "rejected, by owner:\n"+text, args[2][3])
	reason := strings.TrimPrefix(args[3][2], "--reason=")
	assert.LessOrEqual(t, utf8.RuneCountInString(reason), 255)
	assert.True(t, strings.HasPrefix(reason, "rejected: word word"), reason)
	assert.True(t, strings.HasSuffix(reason, "… (full text in the notes)"), reason)
	assert.NotContains(t, reason, "\n")
}

func TestClient_AnswerThatFitsTheReasonWritesNoNote(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", openSignOff, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("close", "", "", 0)
	text := strings.Repeat("x", 255-len("changes: "))

	require.NoError(t, f.client.Answer(context.Background(), "owner", "t-g1", "changes", text))

	assert.Equal(t, []string{"close", "t-g1", "--reason=changes: " + text}, f.args()[2])
	assert.Len(t, f.args(), 3)
}

func TestClient_AnswerDoesNotAddTheNoteTwiceWhenTheSignOffAlreadyHoldsIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-g1","issue_type":"gate","status":"open","labels":["sign-off"],"notes":"changes, by owner:\na\nb"}]`, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("close", "", "", 0)

	require.NoError(t, f.client.Answer(context.Background(), "owner", "t-g1", "changes", "a\nb"))

	for _, call := range f.args() {
		assert.NotEqual(t, "note", call[0])
	}
}

func TestClient_AnswerStopsBeforeTheCloseWhenTheNoteFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", openSignOff, "", 0)
	f.shim.ReplyFor("update", "", "", 0)
	f.shim.ReplyFor("note", "", "boom", 1)

	err := f.client.Answer(context.Background(), "owner", "t-g1", "changes", "a\nb")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "full text of the answer")
	for _, call := range f.args() {
		assert.NotEqual(t, "close", call[0])
	}
}
