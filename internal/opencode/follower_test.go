package opencode_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/opencode"
	"github.com/eleonorayaya/utena/internal/rex"
)

type pane struct {
	mu      sync.Mutex
	screens []string
	vt      string
}

func (p *pane) run(args []string) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if slices.Contains(args, "--format=vt") {
		return []byte(p.vt), nil
	}
	screen := p.screens[0]
	if len(p.screens) > 1 {
		p.screens = p.screens[1:]
	}
	return []byte(screen), nil
}

func newFollower(p *pane, unrecognised time.Duration) (*opencode.Follower, *rex.FakeRunner) {
	runner := &rex.FakeRunner{OnRun: p.run}
	timing := opencode.Timing{Interval: time.Millisecond, Unrecognised: unrecognised}
	return opencode.NewFollower(rex.NewClient(runner), rex.Target{Session: "s"}, "b1", timing), runner
}

func collect(t *testing.T, f *opencode.Follower, n int) []opencode.Update {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out []opencode.Update
	for range n {
		u, err := f.Next(ctx)
		require.NoError(t, err)
		out = append(out, u)
	}
	return out
}

func TestFollower_NormalTurn(t *testing.T) {
	t.Parallel()

	const prompt = "Use the question tool to ask me which colour I prefer, with options red and blue. Wait for my answer."
	p := &pane{screens: []string{fixture(t, "idle")}}
	f, _ := newFollower(p, time.Minute)
	start, err := f.Begin(context.Background(), prompt)
	require.NoError(t, err)
	assert.Equal(t, opencode.Update{State: "idle"}, start)
	p.mu.Lock()
	p.screens = []string{fixture(t, "idle"), fixture(t, "working"), fixture(t, "working"), fixture(t, "done")}
	p.vt = fixture(t, "done_vt")
	p.mu.Unlock()

	got := collect(t, f, 2)
	assert.Equal(t, []opencode.Update{{State: "working"}, {State: "idle"}}, got)
	reply, err := f.Reply(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Great! You prefer red.", reply)
}

func TestFollower_FastTurnStartsByPromptCount(t *testing.T) {
	t.Parallel()

	prompt := "Use the question tool to ask me which colour I prefer, with options red and blue. Wait for my answer."
	p := &pane{screens: []string{fixture(t, "idle")}}
	f, _ := newFollower(p, time.Minute)
	_, err := f.Begin(context.Background(), prompt)
	require.NoError(t, err)
	p.mu.Lock()
	p.screens, p.vt = []string{fixture(t, "done")}, fixture(t, "done_vt")
	p.mu.Unlock()

	got := collect(t, f, 2)
	assert.Equal(t, []opencode.Update{{State: "working"}, {State: "idle"}}, got)
	reply, err := f.Reply(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Great! You prefer red.", reply)
}

func TestFollower_PermissionBlock(t *testing.T) {
	t.Parallel()

	p := &pane{screens: []string{fixture(t, "idle")}}
	f, _ := newFollower(p, time.Minute)
	_, err := f.Begin(context.Background(), "run uname")
	require.NoError(t, err)
	p.mu.Lock()
	p.screens = []string{fixture(t, "working")}
	p.mu.Unlock()
	assert.Equal(t, []opencode.Update{{State: "working"}}, collect(t, f, 1))
	p.mu.Lock()
	p.screens = []string{fixture(t, "permission")}
	p.mu.Unlock()
	assert.Equal(t, []opencode.Update{{State: "blocked", Kind: "permission", Msg: "# Shell command $ uname -a"}}, collect(t, f, 1))
}

func TestFollower_BlockedBeforeAnyWorkingIsSeen(t *testing.T) {
	t.Parallel()

	p := &pane{screens: []string{fixture(t, "idle")}}
	f, _ := newFollower(p, time.Minute)
	_, err := f.Begin(context.Background(), "ask me a colour")
	require.NoError(t, err)
	p.mu.Lock()
	p.screens = []string{fixture(t, "question")}
	p.mu.Unlock()
	assert.Equal(t, []opencode.Update{
		{State: "working"},
		{State: "blocked", Kind: "question", Msg: "Which colour do you prefer?"},
	}, collect(t, f, 2))
}

func TestFollower_Error(t *testing.T) {
	t.Parallel()

	p := &pane{screens: []string{fixture(t, "idle")}}
	f, runner := newFollower(p, time.Minute)
	_, err := f.Begin(context.Background(), "say pong")
	require.NoError(t, err)
	p.mu.Lock()
	p.screens, p.vt = []string{fixture(t, "error_plain")}, fixture(t, "error_vt")
	p.mu.Unlock()
	assert.Equal(t, []opencode.Update{
		{State: "working"},
		{State: "error", Msg: "Model unavailable: homelab/nonexistent"},
	}, collect(t, f, 2))
	assert.Contains(t, runner.Calls()[len(runner.Calls())-1], "capture")
}

func TestFollower_UnrecognisedScreen(t *testing.T) {
	t.Parallel()

	p := &pane{screens: []string{fixture(t, "idle")}}
	f, _ := newFollower(p, 5*time.Millisecond)
	_, err := f.Begin(context.Background(), "x")
	require.NoError(t, err)
	p.mu.Lock()
	p.screens = []string{fixture(t, "unknown")}
	p.mu.Unlock()
	assert.Equal(t, []opencode.Update{{State: "error", Msg: opencode.NotRecognised}}, collect(t, f, 1))
}

func TestFollower_StopsWithItsContext(t *testing.T) {
	t.Parallel()

	p := &pane{screens: []string{fixture(t, "idle")}}
	f, _ := newFollower(p, time.Minute)
	_, err := f.Begin(context.Background(), "x")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = f.Next(ctx)
	assert.ErrorIs(t, err, context.Canceled)
}
