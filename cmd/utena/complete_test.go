package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const directiveLine = "Completion ended with directive: ShellCompDirectiveNoFileComp\n"

func listingHandler(hits *atomic.Int64) http.Handler {
	single := fakeHandler(knownHosts, hits)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hosts" && r.URL.Path != "/workspaces" {
			single.ServeHTTP(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/workspaces" {
			_ = json.NewEncoder(w).Encode(api.WorkspaceListResponse{Workspaces: []api.Workspace{
				{Name: "alpha", Host: "sock", Endpoint: "unix:///x/r.sock"},
				{Name: "beta", Host: "sock", Endpoint: "unix:///x/r.sock"},
				{Name: "gamma", Host: "sock", Endpoint: "unix:///x/r.sock"},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(api.HostListResponse{Hosts: []api.Host{{Name: "alpha", Endpoint: "unix:///a.sock"}, {Name: "beta", Endpoint: "ssh://b"}, {Name: "sock", Endpoint: "unix:///x/r.sock"}}})
	})
}

func fakeEnv(t *testing.T, handler http.Handler, extra map[string]string) environment {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	path, err := writeConfig(t.TempDir(), `{"client":{"server":"`+srv.URL+`"}}`)
	require.NoError(t, err)
	return withEnv(configEnv(path), extra)
}

func withEnv(env environment, extra map[string]string) environment {
	base := env.lookup
	env.lookup = func(name string) (string, bool) {
		if v, ok := extra[name]; ok {
			return v, true
		}
		return base(name)
	}
	return env
}

func complete(t *testing.T, env environment, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	return runAppOn(context.Background(), env, newServerClient(env), runner, &workspace.FakeFiles{}, append([]string{"__complete"}, args...)...)
}

func wsRunner(labels ...string) *rex.FakeRunner {
	return stepFake{ls: sessionsReply(labels...)}.runner()
}

func TestComplete_Candidates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"host rm", []string{"host", "rm", ""}, "alpha\tunix:///a.sock\nbeta\tssh://b\nsock\tunix:///x/r.sock\n:4\n"},
		{"host rm prefix", []string{"host", "rm", "b"}, "beta\tssh://b\n:4\n"},
		{"host rm second arg", []string{"host", "rm", "a", ""}, ":4\n"},
		{"S on new", []string{"workspace", "new", "-S", "al"}, "alpha\tunix:///a.sock\n:4\n"},
		{"S on checkout", []string{"workspace", "checkout", "-S", ""}, "alpha\tunix:///a.sock\nbeta\tssh://b\nsock\tunix:///x/r.sock\n:4\n"},
		{"S on start", []string{"workspace", "start", "-S", "be"}, "beta\tssh://b\n:4\n"},
		{"S on rm", []string{"workspace", "rm", "-S", "be"}, "beta\tssh://b\n:4\n"},
		{"S on ls", []string{"workspace", "ls", "-S", "be"}, "beta\tssh://b\n:4\n"},
		{"src-server", []string{"workspace", "cp", "--src-server", "al"}, "alpha\tunix:///a.sock\n:4\n"},
		{"dst-server", []string{"workspace", "cp", "--dst-server", "be"}, "beta\tssh://b\n:4\n"},
		{"start arg", []string{"workspace", "start", ""}, "alpha\trunning\nbeta\tstopped\ngamma\tstopped\n:4\n"},
		{"start prefix", []string{"workspace", "start", "ga"}, "gamma\tstopped\n:4\n"},
		{"rm arg", []string{"workspace", "rm", "be"}, "beta\tstopped\n:4\n"},
		{"start second arg", []string{"workspace", "start", "alpha", ""}, ":4\n"},
		{"checkout w", []string{"workspace", "checkout", "-w", "al"}, "alpha\trunning\n:4\n"},
		{"checkout repo", []string{"workspace", "checkout", ""}, ":4\n"},
		{"cp src", []string{"workspace", "cp", ""}, "alpha\trunning\nbeta\tstopped\ngamma\tstopped\n:6\n"},
		{"cp dst", []string{"workspace", "cp", "alpha:x", "ga"}, "gamma\tstopped\n:6\n"},
		{"cp path", []string{"workspace", "cp", "alpha:"}, ":6\n"},
		{"cp third", []string{"workspace", "cp", "a", "b", ""}, ":4\n"},
		{"new name", []string{"workspace", "new", ""}, ":4\n"},
		{"branch flag", []string{"workspace", "checkout", "--branch", ""}, ":4\n"},
		{"help", []string{"help", ""}, ":4\n"},
		{"agent run S", []string{"agent", "run", "-S", "be"}, "beta\tssh://b\n:4\n"},
		{"agent run w", []string{"agent", "run", "-w", "al"}, "alpha\trunning\n:4\n"},
		{"agent run kind", []string{"agent", "run", "--kind", ""}, "claude\nopencode\n:4\n"},
		{"agent run kind prefix", []string{"agent", "run", "--kind", "op"}, "opencode\n:4\n"},
		{"agent run name", []string{"agent", "run", "-w", "alpha", ""}, ":4\n"},
		{"agent run prompt", []string{"agent", "run", "-w", "alpha", "a1", ""}, ":4\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var hits atomic.Int64
			env := fakeEnv(t, listingHandler(&hits), nil)
			code, stdout, stderr := complete(t, env, wsRunner("alpha"), tt.args...)
			assert.Equal(t, 0, code)
			assert.Equal(t, tt.want, stdout)
			wantErr := directiveLine
			if strings.HasSuffix(tt.want, ":6\n") {
				wantErr = "Completion ended with directive: ShellCompDirectiveNoSpace, ShellCompDirectiveNoFileComp\n"
			}
			assert.Equal(t, wantErr, stderr)
		})
	}
}

func TestComplete_HostFlagResolvesThroughTheUtenaServer(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	env := fakeEnv(t, listingHandler(&hits), nil)
	runner := wsRunner()
	_, stdout, _ := complete(t, env, runner, "workspace", "start", "-S", "sock", "")
	assert.Equal(t, "alpha\tstopped\nbeta\tstopped\ngamma\tstopped\n:4\n", stdout)
	require.NotEmpty(t, runner.Calls())
	for _, call := range runner.Calls() {
		assert.Equal(t, []string{"--autostart=false", "-S", "unix:///x/r.sock"}, call[:3])
	}
	assert.EqualValues(t, 2, hits.Load())
}

func TestComplete_AgentRunWorkspaceUsesTheHostFlag(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	env := fakeEnv(t, listingHandler(&hits), nil)
	runner := wsRunner()
	_, stdout, _ := complete(t, env, runner, "agent", "run", "-S", "sock", "-w", "")
	assert.Equal(t, "alpha\tstopped\nbeta\tstopped\ngamma\tstopped\n:4\n", stdout)
	require.NotEmpty(t, runner.Calls())
	assert.Equal(t, []string{"--autostart=false", "-S", "unix:///x/r.sock"}, runner.Calls()[0][:3])
}

func TestComplete_CpUsesEachSide(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	env := fakeEnv(t, listingHandler(&hits), nil)
	runner := wsRunner()
	complete(t, env, runner, "workspace", "cp", "--src-server", "sock", "")
	require.NotEmpty(t, runner.Calls())
	assert.Equal(t, "unix:///x/r.sock", runner.Calls()[0][2])
	runner = wsRunner()
	complete(t, env, runner, "workspace", "cp", "--src-server", "sock", "a:b", "")
	require.NotEmpty(t, runner.Calls())
	assert.Equal(t, "--autostart=false", runner.Calls()[0][0])
	assert.Contains(t, runner.Calls()[0], "ls")
}

func TestComplete_WithoutHostFlagWorkspacesComeFromTheUtenaServerAndEachHostsRex(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	env := fakeEnv(t, listingHandler(&hits), nil)
	runner := wsRunner()
	_, stdout, _ := complete(t, env, runner, "workspace", "start", "")
	assert.Contains(t, stdout, "alpha\tstopped")
	assert.EqualValues(t, 1, hits.Load())
	assert.Equal(t, []string{"--autostart=false", "-S", "unix:///x/r.sock", "ls", "--json"}, runner.Calls()[0])
}

func TestCompleter_Sessions(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	env := fakeEnv(t, listingHandler(&hits), nil)
	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) {
		return []byte(`{"sessions":[{"session_id":"s1","label":"one"},{"session_id":"s2"},{"session_id":"s3","label":"one"},{"session_id":"s4","label":"two"}]}`), nil
	}}
	svc := testServices(runner, &workspace.FakeFiles{})
	c := newCompleter(svc, env)
	root := &cobra.Command{Use: "x"}
	root.Flags().String("S", "", "")
	root.SetContext(context.Background())
	fn := c.Sessions("S")

	got, directive := fn(root, nil, "")
	assert.Equal(t, []string{"one\ts1", "two\ts4"}, got)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
	got, _ = fn(root, nil, "t")
	assert.Equal(t, []string{"two\ts4"}, got)
	assert.EqualValues(t, 0, hits.Load())

	require.NoError(t, root.Flags().Set("S", "sock"))
	_, _ = fn(root, nil, "")
	assert.EqualValues(t, 1, hits.Load())
	assert.Equal(t, "unix:///x/r.sock", runner.Calls()[len(runner.Calls())-1][2])
}

func TestComplete_FailuresOfferNothing(t *testing.T) {
	t.Parallel()

	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL
	down.Close()
	fail500 := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	rexErr := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, assert.AnError }}
	blocked := &rex.FakeRunner{OnRunCtx: func(ctx context.Context, _ []string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	noServer, err := writeConfig(t.TempDir(), `{}`)
	require.NoError(t, err)
	downConfig, err := writeConfig(t.TempDir(), `{"client":{"server":"`+downURL+`"}}`)
	require.NoError(t, err)

	var hits atomic.Int64
	tests := []struct {
		name   string
		env    environment
		runner *rex.FakeRunner
		args   []string
	}{
		{"utena server down", configEnv(downConfig), wsRunner(), []string{"host", "rm", ""}},
		{"utena server down for -S", configEnv(downConfig), wsRunner(), []string{"workspace", "start", "-S", "sock", ""}},
		{"utena server 500", fakeEnv(t, fail500, nil), wsRunner(), []string{"host", "rm", ""}},
		{"no client.server", configEnv(noServer), wsRunner(), []string{"host", "rm", ""}},
		{"no client.server for -S", configEnv(noServer), wsRunner(), []string{"workspace", "start", "-S", "sock", ""}},
		{"unknown host", fakeEnv(t, listingHandler(&hits), nil), wsRunner(), []string{"workspace", "start", "-S", "nope", ""}},
		{"rex erroring", fakeEnv(t, listingHandler(&hits), nil), rexErr, []string{"workspace", "start", ""}},
		{"timeout", fakeEnv(t, listingHandler(&hits), map[string]string{"UTENA_PROBE_TIMEOUT": "1ms"}), blocked, []string{"workspace", "start", ""}},
		{"unreadable rex reply", fakeEnv(t, listingHandler(&hits), nil), &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte("garbage"), nil }}, []string{"workspace", "start", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := complete(t, tt.env, tt.runner, tt.args...)
			assert.Equal(t, 0, code)
			assert.Equal(t, ":4\n", stdout)
			assert.Equal(t, directiveLine, stderr)
		})
	}
}

func walk(cmd *cobra.Command, fn func(*cobra.Command)) {
	fn(cmd)
	for _, sub := range cmd.Commands() {
		walk(sub, fn)
	}
}

func TestComplete_EveryCommandAndFlagHasAFunction(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	root := newRoot(&stdout, &stderr, testServices(&rex.FakeRunner{}, &workspace.FakeFiles{}), testEnv())
	count := 0
	walk(root, func(cmd *cobra.Command) {
		if cmd.Runnable() {
			count++
			assert.NotNil(t, cmd.ValidArgsFunction, cmd.CommandPath())
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Value.Type() == "bool" {
				return
			}
			_, ok := cmd.GetFlagCompletionFunc(f.Name)
			assert.True(t, ok, cmd.CommandPath()+" --"+f.Name)
		})
	})
	assert.Greater(t, count, 10)
	help := newHelp(root)
	assert.NotNil(t, help.ValidArgsFunction)
	_, _, err := root.Find([]string{"completion", "bash"})
	assert.NoError(t, err)
}

func TestRegisterCompletions_PanicsOnABadRow(t *testing.T) {
	t.Parallel()

	fn := func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) { return nil, 0 }
	build := func() *cobra.Command {
		root := &cobra.Command{Use: "x"}
		sub := &cobra.Command{Use: "sub", Run: func(*cobra.Command, []string) {}}
		sub.Flags().String("known", "", "")
		root.AddCommand(sub)
		return root
	}
	assert.NotPanics(t, func() {
		registerCompletions(build(), []completion{{command: "sub", flags: map[string]cobra.CompletionFunc{"known": fn}}})
	})
	assert.Panics(t, func() { registerCompletions(build(), []completion{{command: "nope"}}) })
	assert.Panics(t, func() {
		registerCompletions(build(), []completion{{command: "sub", flags: map[string]cobra.CompletionFunc{"unknown": fn}}})
	})
}

func TestCompletion_PrintsAScriptPerShell(t *testing.T) {
	t.Parallel()

	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := runCLI(t, &rex.FakeRunner{}, "completion", shell)
			assert.Equal(t, 0, code, stderr)
			assert.NotEmpty(t, stdout)
			if shell != "bash" {
				return
			}
			bash, err := exec.LookPath("bash")
			if err != nil {
				t.Skip("bash is not on PATH")
			}
			dir := t.TempDir()
			path := dir + "/utena.bash"
			require.NoError(t, os.WriteFile(path, []byte(stdout), 0o600))
			out, err := exec.Command(bash, "-n", path).CombinedOutput()
			assert.NoError(t, err, string(out))
		})
	}
}

func TestCompletion_GroupWithoutShellExitsTwo(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"completion"}, {"completion", "bogus"}} {
		code, stdout, stderr := runCLI(t, &rex.FakeRunner{}, args...)
		assert.Equal(t, 2, code, strings.Join(args, " "))
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "utena: ")
	}
}
