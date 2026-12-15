package workspace

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func screenFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return string(data)
}

// The screens in testdata are captures of real Claude Code panes (rex capture --trim --unwrap).
func TestClaudeFinalMessage_ShortReplyFromARealScreen(t *testing.T) {
	t.Parallel()

	require.Equal(t, "Pong! What would you like to work on?", Claude{}.FinalMessage(screenFile(t, "claude_screen_short.txt")))
}

func TestClaudeFinalMessage_LongMultiParagraphReplyAfterToolCalls(t *testing.T) {
	t.Parallel()

	reply := Claude{}.FinalMessage(screenFile(t, "claude_screen_long.txt"))
	require.True(t, strings.HasPrefix(reply, "ut-gwqq.6 is done:"), reply)
	require.True(t, strings.HasSuffix(reply, "they need a separate task."), reply)
	require.Contains(t, reply, "\n\n- Kind interface: Kind has a new method")
	require.Contains(t, reply, "- agent_send.go:171 and agent_send.go:211")
	require.Contains(t, reply, "\n\nOne thing the reviewer's grep")
	require.NotContains(t, reply, "⏺")
	require.NotContains(t, reply, "Bash(")
	require.NotContains(t, reply, "Cooked")
	require.NotContains(t, reply, "ctrl+o")
}

func TestClaudeFinalMessage_Shapes(t *testing.T) {
	t.Parallel()

	box := "\n────\n❯ \n────\n  ⏵⏵ auto mode on"
	tests := []struct {
		name, screen, want string
	}{
		{"no screen", "", ""},
		{"turn not answered yet", "❯ go\n\n✢ Hashing… (3s)" + box, ""},
		{"mid-turn sentence before a tool call", "❯ go\n\n⏺ Let me look.\n\n⏺ Bash(ls)\n  ⎿  a\n     b\n" + box, ""},
		{"earlier turn is not the reply", "❯ one\n\n⏺ first answer\n\n❯ two\n\n⏺ Bash(ls)\n  ⎿  a\n" + box, ""},
		{
			"text before a tool call is dropped, text after it is kept",
			"❯ go\n\n⏺ Let me look.\n\n⏺ Bash(ls)\n  ⎿  a\n\n⏺ It is a.\n\n  Really.\n\n✻ Cooked for 2s" + box,
			"It is a.\n\nReally.",
		},
		{
			"a reply split over several blocks",
			"❯ go\n⏺ Bash(ls)\n  ⎿  a\n⏺ part one\n⏺ part two\n" + box,
			"part one\n\npart two",
		},
		{
			"indented code stays indented",
			"❯ go\n⏺ Here:\n\n      x := 1\n  done\n✻ Cooked for 2s" + box,
			"Here:\n\n    x := 1\ndone",
		},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, Claude{}.FinalMessage(tt.screen), tt.name)
	}
}

// The OpenCode screen is laid out as OpenCode's TUI draws a turn: the person's message behind a
// "┃" bar, tool calls led by a glyph, the reply indented by three spaces and a "▣" footer.
func TestOpenCodeFinalMessage(t *testing.T) {
	t.Parallel()

	screen := strings.Join([]string{
		"┃",
		"┃  count the go files",
		"┃",
		"",
		"   Let me count them.",
		"",
		"   $ find . -name '*.go' | wc -l",
		"     42",
		"",
		"   There are 42 Go files.",
		"",
		"   They are all under internal.",
		"",
		"   ▣  Build · gpt · 3.2s",
		"",
		"  ┃",
		"  ┃  ",
		"                                    ctrl+p commands",
	}, "\n")
	require.Equal(t, "There are 42 Go files.\n\nThey are all under internal.", OpenCode{}.FinalMessage(screen))
	require.Empty(t, OpenCode{}.FinalMessage("┃  go\n\n   thinking\n"))
	require.Empty(t, OpenCode{}.FinalMessage(""))
}

func TestTurnLines_ReplyComesLastAndOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"done", "reply:", "line1\nline2"}, Turn{State: "done", Reply: "line1\nline2"}.Lines())
	require.Equal(t, []string{"idle"}, Turn{State: "idle"}.Lines())
}
