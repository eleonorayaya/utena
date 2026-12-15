package workspace

import (
	"context"
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"sync"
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
		require.Equal(t, tt.want, claudeReply(tt.screen), tt.name)
	}
}

// The OpenCode screens in testdata are captures of a real OpenCode pane (rex capture --trim --unwrap).
// OpenCode keeps no scrollback, so a tall reply is captured page by page after pageup keys; the
// *_pages files hold the pages from the bottom (the screen as it is) up to the top, split by a rule.
//
//go:embed testdata/opencode_screen_short.txt
var openCodeShort string

//go:embed testdata/opencode_screen_tool.txt
var openCodeTool string

//go:embed testdata/opencode_screen_glob.txt
var openCodeGlob string

//go:embed testdata/opencode_screen_read_pages.txt
var openCodeRead string

//go:embed testdata/opencode_screen_multi_pages.txt
var openCodeMulti string

//go:embed testdata/opencode_screen_long_pages.txt
var openCodeLong string

// pager is a Rex runner that shows a scrolled pane: pageup scrolls toward the first page, pagedown
// back, capture prints the page in view.
type pager struct {
	mu    sync.Mutex
	pages []string
	at    int
	keys  []string
}

func newPager(pageText string) *pager {
	return &pager{pages: strings.Split(pageText, "\n=====PAGE=====\n")}
}

func (p *pager) client() *rex.Client {
	return rex.NewClient(&rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		switch {
		case slices.Contains(args, "capture"):
			return []byte(p.pages[p.at]), nil
		case slices.Contains(args, "pageup"):
			p.keys = append(p.keys, "pageup")
			p.at = min(p.at+1, len(p.pages)-1)
		case slices.Contains(args, "pagedown"):
			p.keys = append(p.keys, "pagedown")
			p.at = max(p.at-1, 0)
		}
		return nil, nil
	}})
}

func openCodeReplyOf(t *testing.T, p *pager) string {
	t.Helper()
	return OpenCode{}.FinalMessage(context.Background(), p.client(), Pane{ID: "b1"})
}

func TestOpenCodeFinalMessage_ShortToolAndGlobRepliesFromRealScreens(t *testing.T) {
	t.Parallel()

	for screen, want := range map[string]string{
		openCodeShort: "Hello!",
		openCodeTool:  "The command printed \"hi-from-tool\".",
		openCodeGlob:  "No markdown files (*.md) were found in the current directory.",
	} {
		p := newPager(screen)
		require.Equal(t, want, openCodeReplyOf(t, p))
		require.Empty(t, p.keys, "a reply that fits the pane is read without scrolling it")
	}
}

func TestOpenCodeFinalMessage_ReplyAfterAToolCallOnARealScreen(t *testing.T) {
	t.Parallel()

	reply := openCodeReplyOf(t, newPager(openCodeRead))
	require.Equal(t, 2, len(strings.Split(reply, "\n\n")), reply)
	require.Contains(t, reply, "\n\nThis file serves as the system's local hostname resolution table,")
	require.True(t, strings.HasSuffix(reply, "broadcast operations on local networks."), reply)
	require.NotContains(t, reply, "▣")
}

func TestOpenCodeFinalMessage_ThreeParagraphsTallerThanThePane(t *testing.T) {
	t.Parallel()

	p := newPager(openCodeMulti)
	reply := openCodeReplyOf(t, p)
	paragraphs := strings.Split(reply, "\n\n")
	require.Len(t, paragraphs, 3, reply)
	require.True(t, strings.HasPrefix(paragraphs[0], "The sea stretches endlessly beneath"), reply)
	require.True(t, strings.HasPrefix(paragraphs[1], "Beneath the churning surface"), reply)
	require.True(t, strings.HasSuffix(paragraphs[2], "living things."), reply)
	// Each line of the reply once, in order: pages overlap and are not repeated.
	require.Equal(t, 1, strings.Count(reply, "Coral reefs bloom"))
	require.NotContains(t, reply, "┃")
	require.Equal(t, 0, p.at, "the pane is scrolled back to the bottom")
}

func TestOpenCodeFinalMessage_LongScrollingReplyIsWhole(t *testing.T) {
	t.Parallel()

	p := newPager(openCodeLong)
	lines := strings.Split(openCodeReplyOf(t, p), "\n")
	require.Len(t, lines, 82)
	for i := 1; i <= 80; i++ {
		require.Equal(t, strconv.Itoa(i)+": the quick brown fox", lines[i-1])
	}
	require.Equal(t, "", lines[80])
	require.Equal(t, "The task is complete and all 80 lines have been written.", lines[81])
	require.Equal(t, 0, p.at, "the pane is scrolled back to the bottom")
}

func TestOpenCodeFinalMessage_NoReplyShapes(t *testing.T) {
	t.Parallel()

	// The turn is still on its prompt: no footer yet.
	running := strings.Split(openCodeShort, "\n")
	running = append(running[:4], running[7:]...)
	require.Empty(t, openCodeReplyOf(t, newPager(strings.Join(running, "\n"))))
	require.Empty(t, openCodeReplyOf(t, newPager("")))
}

func TestTurnLines_ReplyComesLastAndOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"done", "reply:", "line1\nline2"}, Turn{State: "done", Reply: "line1\nline2"}.Lines())
	require.Equal(t, []string{"idle"}, Turn{State: "idle"}.Lines())
}
