package bd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func TestInit_RunsTheExternalInitInTheWorkDirectoryWithNoDirectoryFlagOrActor(t *testing.T) {
	t.Parallel()
	x, shim, w := newTestExec(t)
	shim.WriteOnInit("ut")

	require.NoError(t, x.Init(context.Background()))

	calls := shim.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, []string{"init", "--server", "--external", "--database", "ut", "--prefix", "ut", "--stealth", "--skip-hooks", "--skip-agents"}, calls[0].Args)
	want, err := filepath.EvalSymlinks(w.Dir)
	require.NoError(t, err)
	got, err := filepath.EvalSymlinks(calls[0].Dir)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.NotContains(t, calls[0].Env, "BEADS_DIR")
	assert.Equal(t, w.SharedDir, calls[0].Env["BEADS_SHARED_SERVER_DIR"])
	assert.Equal(t, "34567", calls[0].Env["BEADS_DOLT_SERVER_PORT"])
	assert.Equal(t, "1", calls[0].Env["DO_NOT_TRACK"])
	assert.FileExists(t, filepath.Join(w.Dir, ".beads", "metadata.json"))
}

func TestInit_TheShimWritesNothingWhenNotAskedAndFailsOnANonZeroExit(t *testing.T) {
	t.Parallel()
	x, shim, w := newTestExec(t)

	require.NoError(t, x.Init(context.Background()))
	assert.NoFileExists(t, filepath.Join(w.Dir, ".beads", "metadata.json"))

	shim.WriteOnInit("ut")
	shim.ReplyFor("init", "", "init exploded", 1)
	err := x.Init(context.Background())
	var exitErr *ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, "init exploded", exitErr.Stderr)
	assert.NoFileExists(t, filepath.Join(w.Dir, ".beads", "metadata.json"))
}

func TestInit_IsEndedByTheInitTimeoutFromTheConfig(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	w := testWork(t)
	w.InitTimeout = "300ms"
	x, err := NewExec(shim.Path(), w, baseEnv())
	require.NoError(t, err)
	shim.BlockUntilKilled()

	start := time.Now()
	err = x.Init(context.Background())

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 10*time.Second)
}

func TestRun_StillRefusesInitAndTheServerCommands(t *testing.T) {
	t.Parallel()
	x, shim, _ := newTestExec(t)

	for _, args := range [][]string{{"init"}, {"init", "--external"}, {"dolt", "start"}, {"dolt", "stop"}, {"dolt", "status"}, {"dolt", "killall"}} {
		_, err := x.Run(context.Background(), "owner", args)
		assert.ErrorIs(t, err, ErrDenied, args)
	}
	assert.Empty(t, shim.Calls())
}

const capturedUnreachable = "Error: failed to open database: Dolt server unreachable at 127.0.0.1:34567: dial tcp 127.0.0.1:34567: connect: connection refused\nThe Dolt server may not be running. Try:\n  bd dolt start"

func TestRun_AServerThatIsUnreachableAfterInitIsTheServerDownErrorWithTheStartCommand(t *testing.T) {
	t.Parallel()
	x, shim, w := newTestExec(t)
	require.NoError(t, os.MkdirAll(filepath.Join(w.Dir, ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(w.Dir, ".beads", "metadata.json"), []byte("{}"), 0o600))
	shim.Reply("", capturedUnreachable, 1)

	_, err := x.Run(context.Background(), "owner", []string{"list", "--json"})

	require.ErrorIs(t, err, ErrServerDown)
	assert.Equal(t, "the work server is not running on 127.0.0.1:34567; utena doesn't start it. run: cd "+w.Dir+" && BEADS_DOLT_SHARED_SERVER=1 BEADS_SHARED_SERVER_DIR="+w.SharedDir+" BEADS_DOLT_SERVER_PORT=34567 DO_NOT_TRACK=1 bd dolt start", err.Error())
	assert.Len(t, shim.Calls(), 1, "no retry")
}

func TestRun_AServerThatIsUnreachableBeforeTheFirstInitGetsTheManagedInitCommand(t *testing.T) {
	t.Parallel()
	x, shim, w := newTestExec(t)
	shim.Reply("", capturedUnreachable, 1)

	_, err := x.Run(context.Background(), "owner", []string{"list"})

	require.ErrorIs(t, err, ErrServerDown)
	assert.Equal(t, "the work server is not running on 127.0.0.1:34567; utena doesn't start it. run once: mkdir -p "+w.Dir+" && cd "+w.Dir+" && BEADS_DOLT_SHARED_SERVER=1 BEADS_SHARED_SERVER_DIR="+w.SharedDir+" BEADS_DOLT_SERVER_PORT=34567 DO_NOT_TRACK=1 bd init --server --prefix ut --stealth --skip-hooks --skip-agents", err.Error())
}

func TestRun_AnotherFailureIsStillAnExitError(t *testing.T) {
	t.Parallel()
	x, shim, _ := newTestExec(t)
	shim.Reply("", "Error: something else", 1)

	_, err := x.Run(context.Background(), "owner", []string{"list"})

	var exitErr *ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.NotErrorIs(t, err, ErrServerDown)
}

func TestServerDownError_QuotesPathsThatNeedIt(t *testing.T) {
	t.Parallel()
	w := config.Work{Dir: "/home/a b/utena/work", SharedDir: "/home/it's/work-server", Port: 31411}
	x, err := NewExec(NewShim(t).Path(), w, nil)
	require.NoError(t, err)

	msg := x.DownError().Error()

	assert.Contains(t, msg, "mkdir -p '/home/a b/utena/work' && cd '/home/a b/utena/work'")
	assert.Contains(t, msg, "BEADS_SHARED_SERVER_DIR='/home/it'\\''s/work-server'")
}
