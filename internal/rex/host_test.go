package rex_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestClient_InstallHostBuildsTheCallAndPassesTheTerminalThrough(t *testing.T) {
	t.Parallel()
	runner := &rex.FakeRunner{}
	client := rex.NewClient(runner)
	stdin := strings.NewReader("")
	var stdout, stderr bytes.Buffer

	require.NoError(t, client.InstallHost(context.Background(), "ssh://u@h", "lab", false, stdin, &stdout, &stderr))
	require.NoError(t, client.InstallHost(context.Background(), "ssh://u@h", "lab", true, stdin, &stdout, &stderr))

	assert.Equal(t, [][]string{
		{"--autostart=false", "server", "install", "--label", "lab", "ssh://u@h"},
		{"--autostart=false", "server", "install", "--label", "lab", "--yes", "ssh://u@h"},
	}, runner.Calls())
	calls := runner.Interactive()
	require.Len(t, calls, 2)
	assert.Same(t, stdin, calls[0].Stdin)
	assert.Same(t, &stdout, calls[0].Stdout)
	assert.Same(t, &stderr, calls[0].Stderr)
}

func TestClient_ProbeBuildsTheCallAndBoundsItByTheTimeout(t *testing.T) {
	t.Parallel()
	runner := &rex.FakeRunner{OnRunCtx: func(ctx context.Context, _ []string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}

	start := time.Now()
	err := rex.NewClient(runner).Probe(context.Background(), "unix:///x/r.sock", 200*time.Millisecond)

	require.Error(t, err)
	assert.Less(t, time.Since(start), 3*time.Second)
	assert.Equal(t, [][]string{{"--autostart=false", "-S", "unix:///x/r.sock", "--timeout", "200ms", "server", "status", "--json"}}, runner.Calls())
}

func TestClient_ProbeIsNilWhenRexExitsZero(t *testing.T) {
	t.Parallel()
	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte("{}"), nil }}

	assert.NoError(t, rex.NewClient(runner).Probe(context.Background(), "unix:///x/r.sock", 5*time.Second))
}

func TestExec_RunInteractiveConnectsTheStreamsAndMapsExit(t *testing.T) {
	t.Parallel()
	bin := writeScript(t, `read line; echo "out:$line"; echo "err:$*" >&2`)
	var stdout, stderr bytes.Buffer

	err := rex.NewExec(bin).RunInteractive(context.Background(), []string{"a", "b"}, strings.NewReader("yes\n"), &stdout, &stderr)

	require.NoError(t, err)
	assert.Equal(t, "out:yes\n", stdout.String())
	assert.Equal(t, "err:a b\n", stderr.String())
}

func TestExec_RunInteractiveMapsAnExitStatus(t *testing.T) {
	t.Parallel()
	bin := writeScript(t, "exit 3")

	err := rex.NewExec(bin).RunInteractive(context.Background(), nil, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})

	var exitErr *rex.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.ExitCode())
}
