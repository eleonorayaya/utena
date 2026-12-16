package workspace

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
)

//go:embed testdata/claude_screen_short.txt
var claudeShort string

//go:embed testdata/claude_screen_long.txt
var claudeLong string

// The screens in testdata are captures of real Claude Code panes (rex capture --trim --unwrap).
func TestClaudeFinalMessage_ShortReplyFromARealScreen(t *testing.T) {
	t.Parallel()

	require.Equal(t, "Pong! What would you like to work on?", claudeReply(claudeShort))
}

func TestClaudeFinalMessage_LongMultiParagraphReplyAfterToolCalls(t *testing.T) {
	t.Parallel()

	reply := claudeReply(claudeLong)
	require.True(t, strings.HasPrefix(reply, "task-6 is done:"), reply)
	require.True(t, strings.HasSuffix(reply, "they need a separate task."), reply)
	require.Contains(t, reply, "\n\n- Kind interface: Kind has a new method")
	require.Contains(t, reply, "- agent_send.go:171 and agent_send.go:211")
	require.Contains(t, reply, "\n\nOne thing the reviewer's grep")
	require.NotContains(t, reply, "⏺")
	require.NotContains(t, reply, "Bash(")
	require.NotContains(t, reply, "Cooked")
	require.NotContains(t, reply, "ctrl+o")
}

func TestClaudeFinalMessage_ReadsThePaneThroughRex(t *testing.T) {
	t.Parallel()

	var calls [][]string
	client := rex.NewClient(&rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		calls = append(calls, args)
		return []byte(claudeLong), nil
	}})
	reply := Claude{}.FinalMessage(context.Background(), client, Pane{ID: "b1"})
	require.True(t, strings.HasPrefix(reply, "task-6 is done:"), reply)
	require.Len(t, calls, 1, "one capture, no keys")
	require.Contains(t, calls[0], "capture")

	failing := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, errors.New("rex down") }})
	require.Empty(t, Claude{}.FinalMessage(context.Background(), failing, Pane{ID: "b1"}))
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
		require.Equal(t, tt.want, claudeReply(tt.screen), tt.name)
	}
}

//go:embed testdata/opencode_screen_short.txt
var openCodeShort string

//go:embed testdata/opencode_screen_tool.txt
var openCodeTool string

//go:embed testdata/opencode_screen_tall.txt
var openCodeTall string

// The screens in testdata are captures of real OpenCode 2.x panes (rex capture --trim --unwrap).
func TestOpenCodeFinalMessage_FromRealScreens(t *testing.T) {
	t.Parallel()

	short := openCodeReply(openCodeShort)
	require.True(t, strings.HasPrefix(short, "1. Red - A vibrant"), short)
	require.True(t, strings.HasSuffix(short, "environmental balance."), short)
	require.Contains(t, short, "\n\n2. Blue")
	require.NotContains(t, short, "Build")

	toolReply := openCodeReply(openCodeTool)
	require.True(t, strings.HasPrefix(toolReply, "I see two items in the current directory"), toolReply)
	require.True(t, strings.HasSuffix(toolReply, "visible files in the top level."), toolReply)
	require.NotContains(t, toolReply, "1 command")

	// A reply taller than the pane is cut at its top: what shows is returned.
	tall := openCodeReply(openCodeTall)
	require.True(t, strings.HasPrefix(tall, "33. Thirty-three"), tall)
	require.True(t, strings.HasSuffix(tall, "45. Forty-five"), tall)
}

func TestOpenCodeFinalMessage_Shapes(t *testing.T) {
	t.Parallel()

	foot := "\n     Build · m · 1.0s\n\n  ┃\n  ┃  Build · m\n  ╹▀▀▀"
	for name, tt := range map[string]struct{ screen, want string }{
		"no screen":           {"", ""},
		"turn not answered":   {"  ┃\n  ┃  go\n  ┃\n\n     ⠹ thinking", ""},
		"text before a tool":  {"  ┃  go\n\n     Let me look.\n\n     + 1 command" + foot, ""},
		"text after a tool":   {"  ┃  go\n\n     + 1 command\n\n     Done.\n" + foot, "Done."},
		"earlier turn":        {"     old\n     Build · m · 1.0s\n\n  ┃  next\n" + foot, ""},
		"indented code stays": {"  ┃  go\n\n     Here:\n\n         x := 1\n" + foot, "Here:\n\n    x := 1"},
	} {
		require.Equal(t, tt.want, openCodeReply(tt.screen), name)
	}
}

func TestOpenCodeFinalMessage_ReadsThePaneThroughRex(t *testing.T) {
	t.Parallel()

	var calls [][]string
	client := rex.NewClient(&rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		calls = append(calls, args)
		return []byte(openCodeShort), nil
	}})
	require.NotEmpty(t, OpenCode{}.FinalMessage(context.Background(), client, Pane{ID: "b1"}))
	require.Len(t, calls, 1, "one capture, no keys")
	require.Contains(t, calls[0], "capture")

	failing := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, errors.New("rex down") }})
	require.Empty(t, OpenCode{}.FinalMessage(context.Background(), failing, Pane{ID: "b1"}))
}

func TestTurnLines_ReplyComesLastAndOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"done", "reply:", "line1\nline2"}, Turn{State: "done", Reply: "line1\nline2"}.Lines())
	require.Equal(t, []string{"idle"}, Turn{State: "idle"}.Lines())
}
