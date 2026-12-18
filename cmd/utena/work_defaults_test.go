package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type dialLog struct {
	mu    sync.Mutex
	addrs []string
	down  atomic.Bool
}

func (d *dialLog) dial(_ context.Context, addr string) error {
	d.mu.Lock()
	d.addrs = append(d.addrs, addr)
	d.mu.Unlock()
	if d.down.Load() {
		return errors.New("connection refused")
	}
	return nil
}

func (d *dialLog) seen() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.addrs...)
}

func newFirstUse(t *testing.T) (*projectWorld, *dialLog) {
	t.Helper()
	d := &dialLog{}
	w := &config.Work{Dir: filepath.Join(t.TempDir(), "work"), SharedDir: t.TempDir(), Port: 34567, Timeout: testsupport.PatientTimeout.String()}
	p := newProjectWorldWith(t, "host-a", testsupport.WorkOptions{Settings: w, Unprepared: true, Dial: d.dial})
	return p, d
}

func initArgs() []string {
	return []string{"init", "--server", "--external", "--database", "ut", "--prefix", "ut", "--stealth", "--skip-hooks", "--skip-agents"}
}

func TestFirstUse_TheServerCreatesTheDatabaseOnTheFirstWorkRequestAndThenOnlyRuns(t *testing.T) {
	t.Parallel()
	p, d := newFirstUse(t)
	p.shim.WriteOnInit("ut")
	p.shim.ReplyFor("list", "[]", "", 0)

	code, _, stderr := p.run("work", "ls")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = p.run("work", "ls")
	assert.Equal(t, 0, code, stderr)

	calls := p.shim.Calls()
	require.Len(t, calls, 3)
	assert.Equal(t, initArgs(), calls[0].Args)
	assert.Equal(t, "list", calls[1].Args[4])
	assert.Equal(t, "list", calls[2].Args[4])
	assert.Equal(t, []string{"127.0.0.1:34567"}, d.seen())
	for _, c := range calls {
		assert.Equal(t, p.work.SharedDir, c.Env["BEADS_SHARED_SERVER_DIR"])
		assert.Equal(t, "34567", c.Env["BEADS_DOLT_SERVER_PORT"])
		assert.NotContains(t, c.Env, "BEADS_DIR")
	}
}

func TestFirstUse_ADownDatabaseServerIsExitFourWithNoSideEffectsAndTheNextRequestWorks(t *testing.T) {
	t.Parallel()
	p, d := newFirstUse(t)
	p.shim.WriteOnInit("ut")
	p.shim.ReplyFor("list", "[]", "", 0)
	d.down.Store(true)

	code, stdout, stderr := p.run("work", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "the work database server is not reachable at 127.0.0.1:34567")
	assert.Empty(t, p.shim.Calls())
	assert.NoDirExists(t, p.work.Dir)
	assert.Len(t, d.seen(), 1, "no retry inside a request")

	d.down.Store(false)
	code, _, stderr = p.run("work", "ls")
	assert.Equal(t, 0, code, stderr)
}

func TestFirstUse_AFailedInitIsExitFourAndTheNextRequestStartsClean(t *testing.T) {
	t.Parallel()
	p, _ := newFirstUse(t)
	p.shim.ReplyFor("init", "", "init exploded", 1)

	code, _, stderr := p.run("work", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "init exploded")
	assert.NoDirExists(t, filepath.Join(p.work.Dir, ".beads"))
	p.shim.WriteOnInit("ut")
	p.shim.ReplyFor("init", "", "", 0)
	p.shim.ReplyFor("list", "[]", "", 0)
	code, _, stderr = p.run("work", "ls")
	assert.Equal(t, 0, code, stderr)
}

func TestFirstUse_ProjectCountsPrepareTheDatabaseToo(t *testing.T) {
	t.Parallel()
	p, _ := newFirstUse(t)
	p.shim.WriteOnInit("ut")
	p.add("host-a", "alpha")
	p.reply(noneReply, "[]", "[]")

	code, stdout, stderr := p.run("project", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "NAME   OPEN  READY  BLOCKED  REPOS  BASE\nalpha  0     0      0        -      -\n", stdout)
	assert.Equal(t, initArgs(), p.shim.Calls()[0].Args)
}

func TestFirstUse_ProjectNewAndTheRecordRoutesNeverTouchTheWorkDatabase(t *testing.T) {
	t.Parallel()
	p, d := newFirstUse(t)
	d.down.Store(true)

	code, _, stderr := p.run("project", "new", "alpha")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, p.shim.Calls())
	assert.Empty(t, d.seen())
}
