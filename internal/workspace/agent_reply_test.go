package workspace

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLastClaudeReply_IsTheTextOfTheTurnsFinalMessage(t *testing.T) {
	t.Parallel()

	transcript := `{"type":"user","message":{"content":"go"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"first"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"All done."},{"type":"tool_use","name":"Bash"},{"type":"text","text":"PR: x"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}
not json
`
	// The turn ended on a tool call: the text before it is mid-turn.
	require.Empty(t, lastClaudeReply(transcript))
	require.Equal(t, "first\n\nAll done.\n\nPR: x", lastClaudeReply(strings.Replace(transcript, `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}`+"\n", "", 1)))
	require.Empty(t, lastClaudeReply(""))
	// The last turn ended on a tool call: an earlier turn's text is not its reply.
	require.Empty(t, lastClaudeReply(`{"type":"user","message":{"content":"one"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"earlier"}]}}
{"type":"user","message":{"content":[{"type":"text","text":"two"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}
`))
	// A turn that ends on a tool call has no final message: the sentence before it is mid-turn.
	require.Empty(t, lastClaudeReply(`{"type":"user","message":{"content":"go"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"mid-turn"},{"type":"tool_use","name":"Bash"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}
`))
	// The final message after a tool result is the reply, even when split over several entries.
	require.Equal(t, "part one\n\npart two", lastClaudeReply(`{"type":"user","message":{"content":"go"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"mid-turn"},{"type":"tool_use","name":"Bash"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"part one"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"part two"}]}}
`))
	require.Empty(t, lastClaudeReply(`{"type":"user","message":{"content":"go"}}`))
}

func TestTurnLines_ReplyComesLastAndOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"done", "reply:", "line1\nline2"}, Turn{State: "done", Reply: "line1\nline2"}.Lines())
	require.Equal(t, []string{"idle"}, Turn{State: "idle"}.Lines())
}
