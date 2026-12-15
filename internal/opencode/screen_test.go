package opencode_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/opencode"
)

func fixture(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".txt"))
	require.NoError(t, err)
	return string(data)
}

func TestParseScreen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want opencode.Update
	}{
		{"idle", opencode.Update{State: "idle"}},
		{"done", opencode.Update{State: "idle"}},
		{"working", opencode.Update{State: "working"}},
		{"working_esc", opencode.Update{State: "working"}},
		{"permission", opencode.Update{State: "blocked", Kind: "permission", Msg: "# Shell command $ uname -a"}},
		{"question", opencode.Update{State: "blocked", Kind: "question", Msg: "Which colour do you prefer?"}},
		{"error_plain", opencode.Update{State: "idle"}},
		{"replayed", opencode.Update{State: "idle"}},
		{"unknown", opencode.Update{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, opencode.ParseScreen(fixture(t, tc.name)))
		})
	}
	assert.Equal(t, opencode.Update{}, opencode.ParseScreen(""))
}

func TestPromptCount(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 0, opencode.PromptCount(fixture(t, "idle")))
	assert.Equal(t, 1, opencode.PromptCount(fixture(t, "done")))
	assert.Equal(t, 2, opencode.PromptCount(fixture(t, "replayed")))
}

func TestLastReply(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		prompt string
		want   string
	}{
		{"done", "Use the question tool to ask me which colour I prefer, with options red and blue. Wait for my answer.", "Great! You prefer red."},
		{"multiline", "line one\n\nline three after a blank line", "Done, three lines read."},
		{"split", "say hello", "Firs\nt line.\nSecond line."},
		{"replayed", "second prompt", ""},
		{"idle", "say pong", ""},
		{"unknown", "x", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, opencode.LastReply(fixture(t, tc.name), tc.prompt))
		})
	}
}

func TestTurnError(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Model unavailable: homelab/nonexistent", opencode.TurnError(fixture(t, "error_vt"), "say pong"))
	assert.Empty(t, opencode.TurnError(fixture(t, "error_plain"), "say pong"))
	assert.Empty(t, opencode.TurnError(fixture(t, "done_vt"), "Use the question tool to ask me which colour I prefer, with options red and blue. Wait for my answer."))
	assert.Empty(t, opencode.TurnError(fixture(t, "unknown"), "x"))
}
