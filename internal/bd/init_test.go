package bd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
)

func TestInit_RunsTheExternalInitInTheWorkDirectoryWithNoDirectoryFlagOrActor(t *testing.T) {
	t.Parallel()
	x, shim, w := newBareExec(t, nil)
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
	x, shim, w := newBareExec(t, nil)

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
	x, err := NewExec(shim.Path(), w, baseEnv(), nil)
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

func TestRun_AServerThatIsUnreachableAfterInitIsTheServerDownErrorWithHostAndPortOnly(t *testing.T) {
	t.Parallel()
	x, shim, _ := newTestExec(t)
	shim.Reply("", capturedUnreachable, 1)

	_, err := x.Run(context.Background(), "owner", []string{"list", "--json"})

	require.ErrorIs(t, err, ErrServerDown)
	assert.Equal(t, "the work database server is not reachable at 127.0.0.1:34567", err.Error())
	assert.Len(t, shim.Calls(), 1, "no retry")
}

func TestRun_AServerThatIsUnreachableBeforeTheFirstInitIsTheServerDownErrorWithHostAndPortOnly(t *testing.T) {
	t.Parallel()
	x, shim, w := newBareExec(t, func(context.Context, string) error { return errors.New("refused") })

	_, err := x.Run(context.Background(), "owner", []string{"list"})

	require.ErrorIs(t, err, ErrServerDown)
	assert.Equal(t, "the work database server is not reachable at 127.0.0.1:34567", err.Error())
	assert.Empty(t, shim.Calls(), "no init and no retry")
	assert.NoDirExists(t, filepath.Join(w.Dir, ".beads"))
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

func answers(context.Context, string) error { return nil }

func initCalls(shim *Shim) int {
	n := 0
	for _, c := range shim.Calls() {
		if len(c.Args) > 0 && c.Args[0] == "init" {
			n++
		}
	}
	return n
}

func TestPrepare_AFreshDirectoryWithTheServerAnsweringRunsInitOnce(t *testing.T) {
	t.Parallel()
	x, shim, w := newBareExec(t, answers)
	shim.WriteOnInit("ut")

	require.NoError(t, x.Prepare(context.Background()))
	require.NoError(t, x.Prepare(context.Background()))

	assert.Equal(t, 1, initCalls(shim))
	assert.FileExists(t, filepath.Join(w.Dir, ".beads", "metadata.json"))
}

func TestPrepare_AnInitialisedDirectoryThatIsNotAGitRepositoryBecomesOneWithoutRunningInit(t *testing.T) {
	t.Parallel()
	x, shim, w := newTestExec(t)
	require.NoDirExists(t, filepath.Join(w.Dir, ".git"))

	require.NoError(t, x.Prepare(context.Background()))
	require.NoError(t, x.Prepare(context.Background()))

	assert.DirExists(t, filepath.Join(w.Dir, ".git"))
	assert.Empty(t, shim.Calls())
	assert.FileExists(t, filepath.Join(w.Dir, ".beads", "metadata.json"))
	cmd := exec.Command("git", "config", "--get", "beads.role")
	cmd.Dir = w.Dir
	role, err := cmd.Output()
	require.NoError(t, err)
	assert.Equal(t, "maintainer\n", string(role))
}

func TestPrepare_AnInitialisedDirectoryThatIsAlreadyAGitRepositoryIsLeftAlone(t *testing.T) {
	t.Parallel()
	x, _, w := newTestExec(t)
	require.NoError(t, x.Prepare(context.Background()))
	head, err := os.ReadFile(filepath.Join(w.Dir, ".git", "HEAD"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(w.Dir, ".git", "HEAD"), []byte("ref: refs/heads/kept\n"), 0o600))

	require.NoError(t, x.Prepare(context.Background()))

	got, err := os.ReadFile(filepath.Join(w.Dir, ".git", "HEAD"))
	require.NoError(t, err)
	assert.Equal(t, "ref: refs/heads/kept\n", string(got))
	assert.NotEqual(t, head, got)
}

func TestPrepare_AnInitialisedDirectoryInsideAnotherRepositoryGetsNoRepositoryOfItsOwn(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	parent := t.TempDir()
	cmd := exec.Command("git", "init", "--quiet")
	cmd.Dir = parent
	require.NoError(t, cmd.Run())
	w := testWork(t)
	w.Dir = filepath.Join(parent, "work")
	require.NoError(t, os.MkdirAll(filepath.Join(w.Dir, ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(w.Dir, ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
	x, err := NewExec(shim.Path(), w, baseEnv(), nil)
	require.NoError(t, err)

	require.NoError(t, x.Prepare(context.Background()))

	assert.NoDirExists(t, filepath.Join(w.Dir, ".git"))
}

func TestPrepare_AnInitialisedDirectoryMakesNoCalls(t *testing.T) {
	t.Parallel()
	x, shim, _ := newTestExec(t)

	require.NoError(t, x.Prepare(context.Background()))

	assert.Empty(t, shim.Calls())
}

func TestPrepare_DialsTheConfiguredHostAndPassesAnOffLoopbackHostToInit(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	w := testWork(t)
	w.Host = "dolt.internal"
	var dialed []string
	x, err := NewExec(shim.Path(), w, baseEnv(), func(_ context.Context, addr string) error {
		dialed = append(dialed, addr)
		return nil
	})
	require.NoError(t, err)
	shim.WriteOnInit("ut")

	require.NoError(t, x.Prepare(context.Background()))

	assert.Equal(t, []string{"dolt.internal:34567"}, dialed)
	assert.Equal(t, append(append([]string{}, defaultInit...), "--server-host", "dolt.internal"), shim.Calls()[0].Args)
}

var defaultInit = []string{"init", "--server", "--external", "--database", "ut", "--prefix", "ut", "--stealth", "--skip-hooks", "--skip-agents"}

func TestPrepare_ADialThatFailsIsServerDownWithNoSideEffects(t *testing.T) {
	t.Parallel()
	x, shim, w := newBareExec(t, func(context.Context, string) error { return errors.New("refused") })

	err := x.Prepare(context.Background())

	var down *ServerDownError
	require.ErrorAs(t, err, &down)
	assert.Equal(t, "127.0.0.1", down.Host)
	assert.Empty(t, shim.Calls())
	assert.NoDirExists(t, w.Dir+"/.beads")
}

func TestPrepare_ANilDialIsUnavailable(t *testing.T) {
	t.Parallel()
	x, shim, _ := newBareExec(t, nil)

	var appErr *apperror.Error
	require.ErrorAs(t, x.Prepare(context.Background()), &appErr)
	assert.Equal(t, apperror.Unavailable, appErr.Category)
	assert.Empty(t, shim.Calls())
}

func TestPrepare_AMissingBdIsUnavailableEvenWhileTheServerIsStillBooting(t *testing.T) {
	t.Parallel()
	x, err := NewExec("", testWork(t), baseEnv(), answers)
	require.NoError(t, err)

	for _, call := range []func() error{
		func() error { return x.Prepare(context.Background()) },
		func() error { _, err := x.Run(context.Background(), "owner", []string{"list"}); return err },
	} {
		var appErr *apperror.Error
		require.ErrorAs(t, call(), &appErr)
		assert.Equal(t, apperror.Unavailable, appErr.Category)
		assert.Contains(t, appErr.Message, "bd")
	}
}

func TestPrepare_AFailedInitRemovesThePartialBeadsDirectoryAndTheNextCallStartsClean(t *testing.T) {
	t.Parallel()
	x, shim, w := newBareExec(t, answers)
	partial := filepath.Join(w.Dir, ".beads", "dolt")
	require.NoError(t, os.MkdirAll(partial, 0o700))
	shim.ReplyFor("init", "", "init exploded", 1)

	err := x.Prepare(context.Background())

	require.Error(t, err)
	assert.NoDirExists(t, filepath.Join(w.Dir, ".beads"))
	assert.DirExists(t, w.Dir)
	shim.WriteOnInit("ut")
	shim.ReplyFor("init", "", "", 0)
	require.NoError(t, x.Prepare(context.Background()))
	assert.Equal(t, 2, initCalls(shim))
	assert.FileExists(t, filepath.Join(w.Dir, ".beads", "metadata.json"))
}

func TestPrepare_ADatabaseOtherThanUtRemovesTheBeadsDirectoryToo(t *testing.T) {
	t.Parallel()
	x, shim, w := newBareExec(t, answers)
	shim.WriteOnInit("other")

	err := x.Prepare(context.Background())

	require.Error(t, err)
	assert.NoDirExists(t, filepath.Join(w.Dir, ".beads"))
	assert.Equal(t, 1, initCalls(shim))
}

func TestRun_PreparesFirstSoAWorkCallAndACountBothInitialise(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"list", "--json"}, {"count", "-l", "project:a", "--by-status", "--json"}} {
		x, shim, _ := newBareExec(t, answers)
		shim.WriteOnInit("ut")
		shim.ReplyFor("list", "[]", "", 0)
		shim.ReplyFor("count", "{}", "", 0)

		_, err := x.Run(context.Background(), "owner", args)

		require.NoError(t, err, args)
		calls := shim.Calls()
		require.Len(t, calls, 2, args)
		assert.Equal(t, "init", calls[0].Args[0])
		assert.Equal(t, args[0], calls[1].Args[4])
	}
}

func TestRun_ConcurrentFirstCallsRunOneInit(t *testing.T) {
	t.Parallel()
	x, shim, _ := newBareExec(t, answers)
	shim.WriteOnInit("ut")
	shim.Reply("[]", "", 0)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := x.Run(context.Background(), "owner", []string{"list"})
			assert.NoError(t, err)
		}()
	}
	wg.Wait()

	assert.Equal(t, 1, initCalls(shim))
}

func TestRun_ACancelledRequestStillLetsTheFirstInitFinish(t *testing.T) {
	t.Parallel()
	x, shim, w := newBareExec(t, answers)
	shim.WriteOnInit("ut")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _ = x.Run(ctx, "owner", []string{"list"})

	assert.FileExists(t, filepath.Join(w.Dir, ".beads", "metadata.json"))
}
