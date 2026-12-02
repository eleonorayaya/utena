package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type dialLog struct {
	mu    sync.Mutex
	addrs []string
}

func (d *dialLog) dial(_ context.Context, addr string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.addrs = append(d.addrs, addr)
	return nil
}

type defaults struct {
	*projectWorld
	home string
	dial *dialLog
	src  workSource
}

func newDefaults(t *testing.T, work map[string]any, dial func(context.Context, string) error) *defaults {
	t.Helper()
	p := newProjectWorld(t, "host-a")
	path, ok := p.env.lookup("UTENA_CONFIG")
	require.True(t, ok)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var cfg map[string]any
	require.NoError(t, json.Unmarshal(data, &cfg))
	if work != nil {
		cfg["work"] = work
	}
	data, err = json.Marshal(cfg)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	d := &defaults{projectWorld: p, home: t.TempDir(), dial: &dialLog{}}
	env := p.env
	env.userHomeDir = func() (string, error) { return d.home, nil }
	env.lookPath = func(string) (string, error) { return p.shim.Path(), nil }
	env.dial = d.dial.dial
	if dial != nil {
		env.dial = dial
	}
	d.src = newWorkSource(env, []string{"PATH=" + os.Getenv("PATH")})
	return d
}

func (d *defaults) workDir() string   { return filepath.Join(d.home, "utena", "work") }
func (d *defaults) sharedDir() string { return filepath.Join(d.home, "utena", "work-server") }

func (d *defaults) ls() (int, string, string) { return d.run(d.src, "work", "ls") }

func initArgs() []string {
	return []string{"init", "--server", "--external", "--database", "ut", "--prefix", "ut", "--stealth", "--skip-hooks", "--skip-agents"}
}

func TestFirstUse_AnEmptyConfigUsesTheDefaultsInitialisesOnceAndThenOnlyRuns(t *testing.T) {
	t.Parallel()
	d := newDefaults(t, nil, nil)
	d.shim.WriteOnInit("ut")
	d.shim.Reply("[]", "", 0)

	code, _, stderr := d.ls()
	assert.Equal(t, 0, code, stderr)

	calls := d.shim.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, initArgs(), calls[0].Args)
	want, err := filepath.EvalSymlinks(d.workDir())
	require.NoError(t, err)
	got, err := filepath.EvalSymlinks(calls[0].Dir)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, []string{"--actor", "owner", "-C", d.workDir(), "list", "--json", "--limit", "100", "--readonly"}, calls[1].Args)
	for _, c := range calls {
		assert.Equal(t, d.sharedDir(), c.Env["BEADS_SHARED_SERVER_DIR"])
		assert.Equal(t, "31411", c.Env["BEADS_DOLT_SERVER_PORT"])
		assert.Equal(t, "1", c.Env["DO_NOT_TRACK"])
		assert.NotContains(t, c.Env, "BEADS_DIR")
	}
	assert.Equal(t, []string{"127.0.0.1:31411"}, d.dial.addrs)
	info, err := os.Stat(d.workDir())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	code, _, stderr = d.ls()
	assert.Equal(t, 0, code, stderr)
	assert.Len(t, d.shim.Calls(), 3, "the second command only runs")
	assert.Equal(t, []string{"127.0.0.1:31411"}, d.dial.addrs, "no second probe")
}

func TestFirstUse_AFieldSetInTheConfigChangesOnlyThatField(t *testing.T) {
	t.Parallel()
	d := newDefaults(t, map[string]any{"port": 40001}, nil)
	d.shim.WriteOnInit("ut")
	d.shim.Reply("[]", "", 0)

	code, _, stderr := d.ls()

	assert.Equal(t, 0, code, stderr)
	calls := d.shim.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, "40001", calls[1].Env["BEADS_DOLT_SERVER_PORT"])
	assert.Equal(t, d.sharedDir(), calls[1].Env["BEADS_SHARED_SERVER_DIR"])
	assert.Equal(t, d.workDir(), calls[1].Args[3])
	assert.Equal(t, []string{"127.0.0.1:40001"}, d.dial.addrs)
	assert.NotEqual(t, "3308", calls[1].Env["BEADS_DOLT_SERVER_PORT"])
}

func TestFirstUse_ASetDirectoryAndSharedDirectoryWin(t *testing.T) {
	t.Parallel()
	other := t.TempDir()
	d := newDefaults(t, map[string]any{"dir": filepath.Join(other, "w"), "shared_dir": filepath.Join(other, "s")}, nil)
	d.shim.WriteOnInit("ut")
	d.shim.Reply("[]", "", 0)

	code, _, stderr := d.ls()

	assert.Equal(t, 0, code, stderr)
	calls := d.shim.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, filepath.Join(other, "w"), calls[1].Args[3])
	assert.Equal(t, filepath.Join(other, "s"), calls[1].Env["BEADS_SHARED_SERVER_DIR"])
	assert.NoDirExists(t, d.workDir())
}

func TestFirstUse_NoHomeDirectoryExitsFourWithTheMessageAndNoCall(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	env := p.env
	env.userHomeDir = func() (string, error) { return "", errors.New("no home here") }
	env.lookPath = func(string) (string, error) { return p.shim.Path(), nil }
	env.dial = (&dialLog{}).dial

	code, stdout, stderr := p.run(newWorkSource(env, nil), "work", "ls")

	assert.Equal(t, 4, code)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: work: find home directory: no home here; set it with utena config set work\n", stderr)
	assert.Empty(t, p.shim.Calls())
}

func TestFirstUse_APreparedDirectoryMakesNoProbeAndNoInitCall(t *testing.T) {
	t.Parallel()
	d := newDefaults(t, nil, nil)
	require.NoError(t, os.MkdirAll(filepath.Join(d.workDir(), ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(d.workDir(), ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
	d.shim.Reply("[]", "", 0)

	code, _, stderr := d.ls()

	assert.Equal(t, 0, code, stderr)
	assert.Len(t, d.shim.Calls(), 1)
	assert.NotEqual(t, initArgs(), d.shim.Calls()[0].Args)
	assert.Empty(t, d.dial.addrs)
}

func TestFirstUse_AHalfMadeBeadsDirectoryIsInitialisedAgain(t *testing.T) {
	t.Parallel()
	d := newDefaults(t, nil, nil)
	require.NoError(t, os.MkdirAll(filepath.Join(d.workDir(), ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(d.workDir(), ".beads", ".gitignore"), nil, 0o600))
	d.shim.WriteOnInit("ut")
	d.shim.Reply("[]", "", 0)

	code, _, stderr := d.ls()

	assert.Equal(t, 0, code, stderr)
	calls := d.shim.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, initArgs(), calls[0].Args)
}

func TestFirstUse_InitFailuresExitFour(t *testing.T) {
	t.Parallel()
	t.Run("a non-zero exit carries bd's text", func(t *testing.T) {
		t.Parallel()
		d := newDefaults(t, nil, nil)
		d.shim.ReplyFor("init", "", "init exploded", 1)

		code, stdout, stderr := d.ls()

		assert.Equal(t, 4, code, stderr)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "init exploded")
		assert.Len(t, d.shim.Calls(), 1)
	})
	t.Run("another database name", func(t *testing.T) {
		t.Parallel()
		d := newDefaults(t, nil, nil)
		d.shim.WriteOnInit("stray")

		code, _, stderr := d.ls()

		assert.Equal(t, 4, code, stderr)
		assert.Contains(t, stderr, "work database in "+d.workDir()+" is not ut")
		assert.Len(t, d.shim.Calls(), 1)
	})
	t.Run("no metadata afterwards", func(t *testing.T) {
		t.Parallel()
		d := newDefaults(t, nil, nil)

		code, _, stderr := d.ls()

		assert.Equal(t, 4, code, stderr)
		assert.Contains(t, stderr, "metadata.json")
		assert.Len(t, d.shim.Calls(), 1)
	})
	t.Run("a hung init is ended by init_timeout", func(t *testing.T) {
		t.Parallel()
		d := newDefaults(t, map[string]any{"init_timeout": "300ms"}, nil)
		d.shim.BlockUntilKilled()

		start := time.Now()
		code, _, stderr := d.ls()

		assert.Equal(t, 4, code, stderr)
		assert.Less(t, time.Since(start), 15*time.Second)
	})
	t.Run("the directory cannot be made", func(t *testing.T) {
		t.Parallel()
		d := newDefaults(t, nil, nil)
		require.NoError(t, os.MkdirAll(filepath.Join(d.home, "utena"), 0o700))
		require.NoError(t, os.WriteFile(d.workDir(), []byte("a file"), 0o600))

		code, _, stderr := d.ls()

		assert.Equal(t, 4, code, stderr)
		assert.Contains(t, stderr, "work: create "+d.workDir())
		assert.Contains(t, stderr, "from a sandbox, run the START command once outside it: mkdir -p "+d.workDir())
		assert.NotContains(t, stderr, "not running")
		assert.Contains(t, stderr, "bd init --server --prefix ut")
		assert.Empty(t, d.shim.Calls())
	})
}

func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

func TestFirstUse_ServerDownBeforeInitCreatesNothingAndPrintsTheManagedInitCommand(t *testing.T) {
	t.Parallel()
	port := closedPort(t)
	d := newDefaults(t, map[string]any{"port": port}, dialTCP)
	d.shim.WriteOnInit("ut")

	code, stdout, stderr := d.ls()

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	want := "utena: the work server is not running on 127.0.0.1:" + strconv.Itoa(port) + "; utena doesn't start it. run once: mkdir -p " + d.workDir() + " && cd " + d.workDir() +
		" && BEADS_DOLT_SHARED_SERVER=1 BEADS_SHARED_SERVER_DIR=" + d.sharedDir() + " BEADS_DOLT_SERVER_PORT=" + strconv.Itoa(port) + " DO_NOT_TRACK=1 bd init --server --prefix ut --stealth --skip-hooks --skip-agents\n"
	assert.Equal(t, want, stderr)
	assert.Empty(t, d.shim.Calls())
	assert.NoDirExists(t, d.workDir())
}

func TestFirstUse_AListeningPortLetsTheInitRun(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	d := newDefaults(t, map[string]any{"port": ln.Addr().(*net.TCPAddr).Port}, dialTCP)
	d.shim.WriteOnInit("ut")
	d.shim.Reply("[]", "", 0)

	code, _, stderr := d.ls()

	assert.Equal(t, 0, code, stderr)
	assert.Len(t, d.shim.Calls(), 2)
}

func TestServerDown_AfterInitIsExitFourWithTheStartCommandAndNoRetry(t *testing.T) {
	t.Parallel()
	d := newDefaults(t, map[string]any{"port": 40002}, nil)
	require.NoError(t, os.MkdirAll(filepath.Join(d.workDir(), ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(d.workDir(), ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
	d.shim.Reply("", "Error: failed to open database: Dolt server unreachable at 127.0.0.1:40002: dial tcp 127.0.0.1:40002: connect: connection refused\nThe Dolt server may not be running. Try:\n  bd dolt start", 1)

	code, stdout, stderr := d.ls()

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: the work server is not running on 127.0.0.1:40002; utena doesn't start it. run: cd "+d.workDir()+
		" && BEADS_DOLT_SHARED_SERVER=1 BEADS_SHARED_SERVER_DIR="+d.sharedDir()+" BEADS_DOLT_SERVER_PORT=40002 DO_NOT_TRACK=1 bd dolt start\n", stderr)
	calls := d.shim.Calls()
	require.Len(t, calls, 1)
	for _, c := range calls {
		assert.NotContains(t, c.Args, "dolt")
		assert.NotContains(t, c.Args, "init")
	}
}

func TestServerDown_AnotherBdFailureStillExitsAsBefore(t *testing.T) {
	t.Parallel()
	d := newDefaults(t, nil, nil)
	require.NoError(t, os.MkdirAll(filepath.Join(d.workDir(), ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(d.workDir(), ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
	d.shim.Reply("", "dolt exploded", 1)

	code, _, stderr := d.ls()

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "utena: work ls: dolt exploded")
}

func TestServerDown_ProjectLsPrintsDashesAndTheSameMessage(t *testing.T) {
	t.Parallel()
	port := closedPort(t)
	d := newDefaults(t, map[string]any{"port": port}, dialTCP)
	d.add("host-a", "asumi")

	code, stdout, stderr := d.run(d.src, "project", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Equal(t, "asumi\t-\t-\t-\t\n", stdout)
	assert.Contains(t, stderr, "work counts unavailable: the work server is not running on 127.0.0.1:"+strconv.Itoa(port))
	assert.Empty(t, d.shim.Calls())
	assert.NoDirExists(t, d.workDir())
}

func TestFirstUse_ProjectNewMakesNoBdCallAndProjectLsAndRmReachTheirShimWithAnEmptyConfig(t *testing.T) {
	t.Parallel()
	d := newDefaults(t, nil, nil)
	d.shim.WriteOnInit("ut")
	d.reply(countReply, itemsReply, itemsReply)

	code, _, stderr := d.run(d.src, "project", "new", "asumi")
	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, d.shim.Calls())
	assert.NoDirExists(t, d.workDir())

	code, stdout, stderr := d.run(d.src, "project", "ls")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "asumi\t3\t1\t1\t\n", stdout)

	d.shim.ReplyFor("count", noneReply, "", 0)
	d.shim.ReplyFor("ready", "[]", "", 0)
	d.shim.ReplyFor("blocked", "[]", "", 0)
	code, _, stderr = d.run(d.src, "project", "rm", "asumi")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{}, d.names("host-a"))
	assert.True(t, strings.HasPrefix(d.shim.Calls()[0].Args[0], "init"))
}
