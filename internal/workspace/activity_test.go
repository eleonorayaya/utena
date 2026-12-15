package workspace_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

const rule = "────────────────────────────────────────────────────────────────────────────────"

func claudeScreen(body ...string) string {
	lines := append([]string{}, body...)
	lines = append(lines, rule, "❯ ", rule, "  ⏵⏵ auto mode on · Sonnet 5.5", "  footer notice")
	return strings.Join(lines, "\n")
}

func TestActivity_Masking(t *testing.T) {
	t.Parallel()

	long := make([]string, 40)
	for i := range long {
		long[i] = "line"
	}
	tests := []struct {
		name   string
		app    string
		screen string
		same   string
		differ string
	}{
		{
			name:   "claude: glyph, durations and footer are ignored",
			app:    "claude-code",
			screen: claudeScreen("  ⎿  Running… (26s · timeout 1m 30s)", "✢ Orbiting… (29s · ↓ 91 tokens)"),
			same:   claudeScreen("  ⎿  Running… (32s · timeout 1m 30s)", "· Orbiting… (1m 1s · ↓ 91 tokens)"),
			differ: claudeScreen("  ⎿  Running… (32s · timeout 1m 30s)", "· Orbiting… (35s · ↓ 92 tokens)"),
		},
		{
			name:   "claude: hours and minutes",
			app:    "claude-code",
			screen: claudeScreen("took 1h 2m"),
			same:   claudeScreen("took 9h 59m"),
			differ: claudeScreen("took 9h 59m", "new output"),
		},
		{
			name:   "claude: token counts are not durations",
			app:    "claude-code",
			screen: claudeScreen("↓ 12.3k tokens"),
			same:   claudeScreen("↓ 12.3k tokens"),
			differ: claudeScreen("↓ 12.4k tokens"),
		},
		{
			name:   "claude: no rule pair falls back to the generic rule",
			app:    "claude-code",
			screen: "✻ Orbiting… (3s)\nfooter",
			same:   "✻ Orbiting… (9s)\nfooter",
			differ: "· Orbiting… (9s)\nfooter",
		},
		{
			name:   "other app: braille and block characters and durations are dropped",
			app:    "other",
			screen: "  ⠋ Thinking… 3s\n▀▄ bar\n> Ready?",
			same:   "  ⠙ Thinking… 1m 4s\n▄▀ bar\n> Ready?",
			differ: "  ⠙ Thinking… 1m 4s\n▄▀ bar\nnew line\n> Ready?",
		},
		{
			name:   "other app: legacy computing spinner glyphs are dropped",
			app:    "other",
			screen: "🯦 esc interrupt · Build\n> Ready?",
			same:   "🯧 esc interrupt · Build\n> Ready?",
			differ: "🯧 esc interrupt · Build\nnew line\n> Ready?",
		},
		{
			name:   "only the last 30 lines count",
			app:    "other",
			screen: "old A\n" + strings.Join(long[:30], "\n"),
			same:   "old B\n" + strings.Join(long[:30], "\n"),
			differ: "old B\n" + strings.Join(long[:29], "\n") + "\nchanged",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, workspace.Activity(tc.app, tc.screen), workspace.Activity(tc.app, tc.same))
			assert.NotEqual(t, workspace.Activity(tc.app, tc.screen), workspace.Activity(tc.app, tc.differ))
		})
	}
}

func TestActivity_ClaudeKeepsGlyphsOutsideTheRulePair(t *testing.T) {
	t.Parallel()

	assert.NotEqual(t, workspace.Activity("other", "✻ a"), workspace.Activity("other", "· a"))
}
