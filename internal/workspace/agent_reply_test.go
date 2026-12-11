package workspace

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLastClaudeReply_IsTheTextOfTheLastAssistantEntryWithText(t *testing.T) {
	t.Parallel()

	transcript := `{"type":"user","message":{"content":"go"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"first"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"All done."},{"type":"tool_use","name":"Bash"},{"type":"text","text":"PR: x"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}
not json
`
	require.Equal(t, "All done.\n\nPR: x", lastClaudeReply(transcript))
	require.Empty(t, lastClaudeReply(""))
	require.Empty(t, lastClaudeReply(`{"type":"user","message":{"content":"go"}}`))
}

func TestTurnLines_ReplyComesLastAndOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"done", "reply:", "line1\nline2"}, Turn{State: "done", Reply: "line1\nline2"}.Lines())
	require.Equal(t, []string{"idle"}, Turn{State: "idle"}.Lines())
}
