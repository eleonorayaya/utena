package main

import (
	"bytes"
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type testUtenaServer struct {
	db  *database.DB
	url string
	env environment
}

func startUtenaServer(t *testing.T, vars map[string]string) testUtenaServer {
	t.Helper()
	db := testsupport.NewMigratedDB(t)
	logger := testsupport.Logger()
	srv := httptest.NewServer(server.NewHandler(logger, testsupport.Token, host.NewController(host.NewService(host.NewStore(db)), logger)))
	t.Cleanup(srv.Close)
	return testUtenaServer{db: db, url: srv.URL, env: envFor(t, srv.URL, vars)}
}

func envFor(t *testing.T, serverURL string, vars map[string]string) environment {
	t.Helper()
	body := "{}"
	if serverURL != "" {
		body = `{"client":{"server":"` + serverURL + `"}}`
	}
	path, err := writeConfig(t.TempDir(), body)
	require.NoError(t, err)
	env := configEnv(path)
	base := env.lookup
	env.lookup = func(name string) (string, bool) {
		if v, ok := vars[name]; ok {
			return v, true
		}
		return base(name)
	}
	return env
}

type result struct {
	code           int
	stdout, stderr *bytes.Buffer
}

func runHost(t *testing.T, env environment, runner *rex.FakeRunner, stdin io.Reader, args ...string) result {
	t.Helper()
	env.stdin = stdin
	var stdout, stderr bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), testsupport.PatientTimeout)
	defer cancel()
	code := runWithEnvironment(ctx, args, &stdout, &stderr, testServices(runner, &workspace.FakeFiles{}), env)
	return result{code: code, stdout: &stdout, stderr: &stderr}
}

func (r testUtenaServer) names(t *testing.T) []string {
	t.Helper()
	var names []string
	require.NoError(t, r.db.Gorm().Model(&model.Host{}).Order("name").Pluck("name", &names).Error)
	return names
}

func TestHostAdd_InstallsOverSSHWithTheTerminalThenRecords(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	runner := &rex.FakeRunner{}
	stdin := strings.NewReader("")

	res := runHost(t, utenaServer.env, runner, stdin, "host", "new", "lab", "ssh://u@h")

	assert.Equal(t, 0, res.code, res.stderr.String())
	assert.Empty(t, res.stdout.String())
	assert.Equal(t, [][]string{{"--autostart=false", "server", "install", "--label", "lab", "ssh://u@h"}}, runner.Calls())
	calls := runner.Interactive()
	require.Len(t, calls, 1)
	assert.Same(t, stdin, calls[0].Stdin)
	assert.Same(t, res.stdout, calls[0].Stdout)
	assert.Same(t, res.stderr, calls[0].Stderr)
	assert.Equal(t, []string{"lab"}, utenaServer.names(t))
}

func TestHostAdd_ForwardsYesBeforeTheEndpoint(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	runner := &rex.FakeRunner{}

	res := runHost(t, utenaServer.env, runner, nil, "host", "new", "lab", "ssh://u@h", "--yes")

	assert.Equal(t, 0, res.code, res.stderr.String())
	assert.Equal(t, [][]string{{"--autostart=false", "server", "install", "--label", "lab", "--yes", "ssh://u@h"}}, runner.Calls())
}

func TestHostAdd_RecordsNothingWhenTheInstallFails(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	runner := &rex.FakeRunner{OnInteractive: func(context.Context, []string, io.Reader, io.Writer, io.Writer) error {
		return &rex.ExitError{Status: 1}
	}}

	res := runHost(t, utenaServer.env, runner, nil, "host", "new", "dead", "ssh://nobody@127.0.0.1:1", "--yes")

	assert.Equal(t, 4, res.code)
	assert.Contains(t, res.stderr.String(), "utena: host new: install: ")
	assert.Empty(t, utenaServer.names(t))
}

func TestHostAdd_RecordsOtherEndpointFormsWithoutCallingRex(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	runner := &rex.FakeRunner{}

	res := runHost(t, utenaServer.env, runner, nil, "host", "new", "here", "unix:///x/r.sock")

	assert.Equal(t, 0, res.code, res.stderr.String())
	assert.Empty(t, runner.Calls())
	assert.Equal(t, []string{"here"}, utenaServer.names(t))
}

func TestHostAdd_ARefusedNameOrEndpointNeverCallsRex(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	require.Zero(t, runHost(t, utenaServer.env, &rex.FakeRunner{}, nil, "host", "new", "taken", "unix:///x/r.sock").code)
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"existing name", []string{"taken", "ssh://u@h"}, 1},
		{"invalid name", []string{"Bad_Name", "ssh://u@h"}, 2},
		{"leading dash", []string{"-x", "ssh://u@h"}, 2},
		{"password", []string{"new", "ssh://u:secret@h"}, 2},
		{"scheme", []string{"new", "ftp://x"}, 2},
		{"no scheme", []string{"new", "h:22"}, 2},
		{"space", []string{"new", "ssh://h/a b"}, 2},
		{"empty", []string{"new", ""}, 2},
		{"one argument", []string{"new"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := &rex.FakeRunner{}

			res := runHost(t, utenaServer.env, runner, nil, append([]string{"host", "new", "--"}, tt.args...)...)

			assert.Equal(t, tt.code, res.code, res.stderr.String())
			assert.Empty(t, runner.Calls())
		})
	}
	assert.Equal(t, []string{"taken"}, utenaServer.names(t))
}

func TestHostAdd_ExitsFourWithoutAServerOrWhenTheUtenaServerFails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  environment
	}{
		{"no client.server", envFor(t, "", nil)},
		{"unreachable", envFor(t, "http://127.0.0.1:1", nil)},
		{"never answers", envFor(t, "http://"+testsupport.HangingListener(t), map[string]string{"UTENA_TIMEOUT": "300ms"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runner := &rex.FakeRunner{}
			start := time.Now()

			res := runHost(t, tt.env, runner, nil, "host", "new", "lab", "ssh://u@h")

			assert.Equal(t, 4, res.code, res.stderr.String())
			assert.Empty(t, runner.Calls())
			assert.Less(t, time.Since(start), 5*time.Second)
		})
	}
}

func TestHostLs_ProbesEachHostAndPrintsInNameOrder(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	for name, endpoint := range map[string]string{"b": "unix:///b.sock", "a": "ssh://u@a", "c": "unix:///c.sock"} {
		require.Zero(t, runHost(t, utenaServer.env, &rex.FakeRunner{}, nil, "host", "new", name, endpoint, "--yes").code)
	}
	runner := &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		if args[2] == "unix:///c.sock" {
			return nil, &rex.ExitError{Status: 1, Stderr: "not running"}
		}
		return []byte("{}"), nil
	}}

	res := runHost(t, utenaServer.env, runner, nil, "host", "ls")

	assert.Equal(t, 0, res.code, res.stderr.String())
	assert.Equal(t, "NAME  ENDPOINT        STATUS\na     ssh://u@a       reachable\nb     unix:///b.sock  reachable\nc     unix:///c.sock  not reachable\n", res.stdout.String())
	assert.ElementsMatch(t, [][]string{
		{"--autostart=false", "-S", "ssh://u@a", "--timeout", "5s", "server", "status", "--json"},
		{"--autostart=false", "-S", "unix:///b.sock", "--timeout", "5s", "server", "status", "--json"},
		{"--autostart=false", "-S", "unix:///c.sock", "--timeout", "5s", "server", "status", "--json"},
	}, runner.Calls())
}

func TestHostLs_PrintsNothingForAnEmptyUtenaServer(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	runner := &rex.FakeRunner{}

	res := runHost(t, utenaServer.env, runner, nil, "host", "ls")

	assert.Equal(t, 0, res.code)
	assert.Empty(t, res.stdout.String())
	assert.Empty(t, runner.Calls())
}

func TestHostLs_CutsAProbeOffAtTheProbeTimeout(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, map[string]string{"UTENA_PROBE_TIMEOUT": "300ms"})
	require.Zero(t, runHost(t, utenaServer.env, &rex.FakeRunner{}, nil, "host", "new", "slow", "unix:///slow.sock").code)
	runner := &rex.FakeRunner{OnRunCtx: func(ctx context.Context, _ []string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	start := time.Now()

	res := runHost(t, utenaServer.env, runner, nil, "host", "ls")

	assert.Equal(t, 0, res.code, res.stderr.String())
	assert.Equal(t, "NAME  ENDPOINT           STATUS\nslow  unix:///slow.sock  not reachable\n", res.stdout.String())
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, "300ms", runner.Calls()[0][4])
}

func TestHostRm_RemovesAndRefuses(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	for _, name := range []string{"gone", "busy"} {
		require.Zero(t, runHost(t, utenaServer.env, &rex.FakeRunner{}, nil, "host", "new", name, "unix:///"+name+".sock").code)
	}
	var busy model.Host
	require.NoError(t, utenaServer.db.Gorm().Where("name = ?", "busy").Take(&busy).Error)
	require.NoError(t, utenaServer.db.Gorm().Create(&model.Workspace{Name: "w", HostID: busy.ID}).Error)
	runner := &rex.FakeRunner{}

	tests := []struct {
		name string
		args []string
		code int
	}{
		{"removes", []string{"gone"}, 0},
		{"unknown", []string{"gone"}, 1},
		{"has workspaces", []string{"busy"}, 1},
		{"bad name", []string{"Bad_Name"}, 2},
		{"no name", nil, 2},
	}
	for _, tt := range tests {
		res := runHost(t, utenaServer.env, runner, nil, append([]string{"host", "rm"}, tt.args...)...)

		assert.Equal(t, tt.code, res.code, "%s: %s", tt.name, res.stderr.String())
		assert.Empty(t, res.stdout.String(), tt.name)
	}
	assert.Equal(t, []string{"busy"}, utenaServer.names(t))
	assert.Empty(t, runner.Calls())
}

func TestHostRm_ExitsFourWithoutAServer(t *testing.T) {
	t.Parallel()

	res := runHost(t, envFor(t, "", nil), &rex.FakeRunner{}, nil, "host", "rm", "lab")

	assert.Equal(t, 4, res.code)
	assert.Contains(t, res.stderr.String(), "client.server")
}

func TestHostCommands_RejectABadClientSetting(t *testing.T) {
	t.Parallel()
	env := envFor(t, "http://127.0.0.1:1", map[string]string{"UTENA_TIMEOUT": "soon"})

	res := runHost(t, env, &rex.FakeRunner{}, nil, "host", "ls")

	assert.Equal(t, 2, res.code)
	assert.Contains(t, res.stderr.String(), "client.timeout")
}

func runnerFor(name string) *rex.FakeRunner {
	switch name {
	case "checkout":
		return stepFake{ls: withNames("demo")}.runner()
	case "start":
		return startFake{}.runner()
	case "rm":
		return rmFake{}.runner()
	case "ls":
		return stepFake{ls: withNames("a")}.runner()
	case "cp":
		return &rex.FakeRunner{}
	}
	return stepFake{}.runner()
}

var hostFlagCommands = map[string][]string{
	"new":      {"workspace", "new", "--host", "sock", "demo"},
	"checkout": {"workspace", "checkout", "-S", "sock", "demo", "/a/r"},
	"start":    {"workspace", "start", "-S", "sock", "demo"},
	"rm":       {"workspace", "rm", "-S", "sock", "demo"},
	"ls":       {"workspace", "ls", "--host", "sock"},
}

func TestServerFlag_AnUnknownNameExitsTwoWithoutCallingRex(t *testing.T) {
	t.Parallel()
	for name, args := range hostFlagCommands {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args = append([]string(nil), args...)
			for i, a := range args {
				if a == "sock" {
					args[i] = "nosuch"
				}
			}
			runner := &rex.FakeRunner{}

			code, _, stderr := runApp(context.Background(), testEnv(), runner, &workspace.FakeFiles{}, args...)

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, "nosuch")
			assert.Empty(t, runner.Calls())
		})
	}
}

func TestServerFlag_ARawValueOrAPathIsRefusedWithoutARequest(t *testing.T) {
	t.Parallel()
	var hits atomic.Int64
	srv := httptest.NewServer(fakeHandler(knownHosts, &hits))
	t.Cleanup(srv.Close)
	env := envFor(t, srv.URL, nil)
	for _, value := range []string{"a/b", "unix:///x/r.sock", "Upper", "", "../x"} {
		runner := &rex.FakeRunner{}

		code, _, stderr := runApp(context.Background(), env, runner, &workspace.FakeFiles{}, "workspace", "new", "--host", value, "demo")

		assert.Equal(t, 2, code, "%q: %s", value, stderr)
		assert.Empty(t, runner.Calls())
	}
	assert.Zero(t, hits.Load())
}

func TestServerFlag_ExitsFourWithoutAServerOrWhenTheUtenaServerFailsAndNeverCallsRex(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  environment
	}{
		{"no client.server", envFor(t, "", nil)},
		{"unreachable", envFor(t, "http://127.0.0.1:1", nil)},
		{"never answers", envFor(t, "http://"+testsupport.HangingListener(t), map[string]string{"UTENA_TIMEOUT": "300ms"})},
	}
	for name, args := range hostFlagCommands {
		for _, tt := range tests {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				runner := &rex.FakeRunner{}
				start := time.Now()

				code, _, stderr := runApp(context.Background(), tt.env, runner, &workspace.FakeFiles{}, args...)

				assert.Equal(t, 4, code, stderr)
				assert.Empty(t, runner.Calls())
				assert.Less(t, time.Since(start), 5*time.Second)
			})
		}
	}
}

func TestHostRouting_EveryWorkspaceCommandReachesRexThroughTheHostsEndpoint(t *testing.T) {
	t.Parallel()
	commands := map[string][]string{
		"new":      {"workspace", "new", "--host", "sock", "demo"},
		"checkout": {"workspace", "checkout", "demo", "/a/r"},
		"start":    {"workspace", "start", "demo"},
		"rm":       {"workspace", "rm", "demo"},
		"ls":       {"workspace", "ls", "--host", "sock"},
		"cp":       {"workspace", "cp", "demo:a.md", "other:"},
	}
	for name, args := range commands {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runner := runnerFor(name)

			var seed []string
			if name != "new" && name != "ls" {
				seed = []string{"demo"}
			}
			rw := newUtenaWorld(t, "h", seed...)
			if len(seed) > 0 {
				rw.placeOn("demo", "sock")
			}
			_, err := rw.client.AddWorkspace(context.Background(), "other", "sock")
			require.NoError(t, err)

			code, _, stderr := runAppOn(context.Background(), rw.env, rw.client, runner, &workspace.FakeFiles{Entries: []string{"a.md"}}, args...)

			require.Equal(t, 0, code, stderr)
			require.NotEmpty(t, runner.Calls())
			for _, call := range runner.Calls() {
				assert.Contains(t, strings.Join(call, " "), "-S unix:///x/r.sock", call)
			}
		})
	}
}

func TestServerFlag_WithoutItTheUtenaServerIsNotContactedEvenWithABrokenConfig(t *testing.T) {
	t.Parallel()
	var hits atomic.Int64
	srv := httptest.NewServer(fakeHandler(knownHosts, &hits))
	t.Cleanup(srv.Close)
	path, err := writeConfig(t.TempDir(), "{not json")
	require.NoError(t, err)

	for name, args := range map[string][]string{
		"cp": {"workspace", "cp", "ws1:a.md", "ws2:"},
	} {
		runner := runnerFor(name)

		code, _, stderr := runApp(context.Background(), configEnv(path), runner, &workspace.FakeFiles{Entries: []string{"a.md"}}, args...)

		assert.Equal(t, 0, code, "%q: %s", args, stderr)
		for _, call := range runner.Calls() {
			assert.NotContains(t, call, "-S")
		}
	}
	assert.Zero(t, hits.Load())
}
