package bd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/config"
)

// patient copies testsupport.PatientTimeout: this is package bd and testsupport imports bd, so it can't be imported here.
const patient = 30 * time.Second

func testWork(t *testing.T) config.Work {
	t.Helper()
	return config.Work{Dir: t.TempDir(), SharedDir: t.TempDir(), Port: 34567}
}

func baseEnv() []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"KEEP=1",
		"BEADS_DIR=/nowhere",
		"BEADS_ACTOR=someone",
		"BEADS_DOLT_SERVER_HOST=elsewhere",
		"BD_ACTOR=someone-else",
		"BD_DISABLE_METRICS=0",
		"BEADS_DOLT_SERVER_PORT=1111",
		"DO_NOT_TRACK=0",
	}
}

func newTestExec(t *testing.T) (*Exec, *Shim, config.Work) {
	t.Helper()
	shim := NewShim(t)
	w := testWork(t)
	require.NoError(t, os.MkdirAll(filepath.Join(w.Dir, ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(w.Dir, ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
	x, err := NewExec(shim.Path(), w, baseEnv(), nil)
	require.NoError(t, err)
	return x, shim, w
}

func newBareExec(t *testing.T, dial func(context.Context, string) error) (*Exec, *Shim, config.Work) {
	t.Helper()
	shim := NewShim(t)
	w := testWork(t)
	x, err := NewExec(shim.Path(), w, baseEnv(), dial)
	require.NoError(t, err)
	return x, shim, w
}

func TestExec_AddsActorDirectoryAndServerSettings(t *testing.T) {
	t.Parallel()
	x, shim, w := newTestExec(t)
	shim.Reply("hello\n", "", 0)

	out, err := x.Run(context.Background(), "alice", []string{"list", "--json"})

	require.NoError(t, err)
	assert.Equal(t, "hello\n", string(out))
	calls := shim.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, []string{"--actor", "alice", "-C", w.Dir, "list", "--json"}, calls[0].Args)
	assert.Equal(t, map[string]string{
		"DO_NOT_TRACK":             "1",
		"BD_DISABLE_METRICS":       "1",
		"BEADS_DOLT_SHARED_SERVER": "1",
		"BEADS_SHARED_SERVER_DIR":  w.SharedDir,
		"BEADS_DOLT_SERVER_PORT":   "34567",
	}, calls[0].Env)
}

func TestExec_StripsBeadsAndBdVariables(t *testing.T) {
	t.Parallel()
	w := config.Work{Dir: "/d", SharedDir: "/s", Port: 4000}

	env := buildEnv(baseEnv(), w)

	assert.Contains(t, env, "KEEP=1")
	for _, kv := range env {
		assert.NotContains(t, kv, "someone")
		assert.NotContains(t, kv, "elsewhere")
		assert.NotContains(t, kv, "/nowhere")
	}
	assert.Equal(t, []string{
		"DO_NOT_TRACK=1",
		"BD_DISABLE_METRICS=1",
		"BEADS_DOLT_SHARED_SERVER=1",
		"BEADS_SHARED_SERVER_DIR=/s",
		"BEADS_DOLT_SERVER_PORT=4000",
	}, env[len(env)-5:])
	assert.Equal(t, []string{"BEADS_DOLT_SERVER_PORT=4000"}, filterPrefix(env, "BEADS_DOLT_SERVER_PORT="))
	assert.Equal(t, []string{"DO_NOT_TRACK=0", "DO_NOT_TRACK=1"}, filterPrefix(env, "DO_NOT_TRACK="), "a duplicate stays, but the added value comes last and wins")
}

func filterPrefix(env []string, prefix string) []string {
	var out []string
	for _, kv := range env {
		if len(kv) >= len(prefix) && kv[:len(prefix)] == prefix {
			out = append(out, kv)
		}
	}
	return out
}

func TestExec_RefusesWithoutSettings(t *testing.T) {
	t.Parallel()
	good := func(t *testing.T) config.Work { return testWork(t) }
	tests := map[string]struct {
		mutate func(*config.Work)
		path   string // "" keeps the shim
		actor  string
		want   any
	}{
		"no directory":         {mutate: func(w *config.Work) { w.Dir = "" }, actor: "a", want: ErrNotConfigured},
		"no shared directory":  {mutate: func(w *config.Work) { w.SharedDir = "" }, actor: "a", want: ErrNotConfigured},
		"no port":              {mutate: func(w *config.Work) { w.Port = 0 }, actor: "a", want: ErrNotConfigured},
		"relative directory":   {mutate: func(w *config.Work) { w.Dir = "rel/dir" }, actor: "a", want: ErrNotConfigured},
		"relative shared dir":  {mutate: func(w *config.Work) { w.SharedDir = "rel" }, actor: "a", want: ErrNotConfigured},
		"port too big":         {mutate: func(w *config.Work) { w.Port = 65536 }, actor: "a", want: ErrNotConfigured},
		"negative port":        {mutate: func(w *config.Work) { w.Port = -1 }, actor: "a", want: ErrNotConfigured},
		"empty path":           {path: "-", actor: "a", want: apperror.Unavailable},
		"relative path":        {path: "bd", actor: "a", want: ErrBadPath},
		"empty actor":          {actor: "", want: ErrBadActor},
		"actor with a space":   {actor: "a b", want: ErrBadActor},
		"actor with a newline": {actor: "a\nb", want: ErrBadActor},
		"actor with a dash":    {actor: "-x", want: ErrBadActor},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shim := NewShim(t)
			w := good(t)
			if tc.mutate != nil {
				tc.mutate(&w)
			}
			path := shim.Path()
			switch tc.path {
			case "-":
				path = ""
			case "":
			default:
				path = tc.path
			}

			x, err := NewExec(path, w, baseEnv(), nil)
			if err == nil {
				_, err = x.Run(context.Background(), tc.actor, []string{"list"})
			}

			if cat, ok := tc.want.(apperror.Category); ok {
				var appErr *apperror.Error
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, cat, appErr.Category)
			} else {
				require.ErrorIs(t, err, tc.want.(error))
			}
			assert.Empty(t, shim.Calls())
		})
	}
}

func TestExec_DenyList(t *testing.T) {
	t.Parallel()
	denied := map[string][]string{
		"delete --force":                      {"delete", "ID", "--force"},
		"list --force":                        {"list", "--force"},
		"show --force=true":                   {"show", "ID", "--force=true"},
		"dep rm --force":                      {"dep", "rm", "ID", "DEP", "--force"},
		"update -- --force":                   {"update", "ID", "--", "--force"},
		"close -f":                            {"close", "ID", "-f"},
		"close -fq":                           {"close", "ID", "-fq"},
		"close -qf":                           {"close", "ID", "-qf"},
		"done -f":                             {"done", "ID", "-f"},
		"delete -f":                           {"delete", "ID", "-f"},
		"purge -f":                            {"purge", "-f"},
		"flatten -f":                          {"flatten", "-f"},
		"gc -f":                               {"gc", "-f"},
		"compact -f":                          {"compact", "-f"},
		"prune -f":                            {"prune", "-f"},
		"orphans -f":                          {"orphans", "-f"},
		"update --force":                      {"update", "ID", "--force"},
		"update --status":                     {"update", "ID", "--status", "closed"},
		"update --status=":                    {"update", "ID", "--status=closed"},
		"update -s":                           {"update", "ID", "-s", "closed"},
		"update -sclosed":                     {"update", "ID", "-sclosed"},
		"update -as":                          {"update", "ID", "-as"},
		"epic close-eligible":                 {"epic", "close-eligible"},
		"epic --json close-eligible":          {"epic", "--json", "close-eligible"},
		"dolt --json stop":                    {"dolt", "--json", "stop"},
		"dolt start":                          {"dolt", "start"},
		"dolt status":                         {"dolt", "status"},
		"dolt killall":                        {"dolt", "killall"},
		"sql":                                 {"sql"},
		"sql with a query":                    {"sql", "select 1"},
		"batch":                               {"batch"},
		"init":                                {"init"},
		"a flag first":                        {"--json", "list"},
		"no arguments":                        {},
		"--actor":                             {"list", "--actor", "x"},
		"--actor first":                       {"--actor", "x", "list"},
		"--actor=":                            {"list", "--actor=x"},
		"-C":                                  {"list", "-C", "x"},
		"-Cx":                                 {"list", "-Cx"},
		"-qCx":                                {"list", "-qCx"},
		"--directory":                         {"list", "--directory", "x"},
		"--directory=":                        {"list", "--directory=x"},
		"--db":                                {"list", "--db", "x"},
		"--db=":                               {"list", "--db=x"},
		"--database":                          {"list", "--database", "x"},
		"--database=":                         {"list", "--database=x"},
		"--global":                            {"list", "--global"},
		"create text equal to a denied token": {"create", "title", "--", "--force"},
	}
	allowed := map[string][]string{
		"close with a reason": {"close", "ID", "--reason", "x"},
		"close --force":       {"close", "ID", "--force", "--reason=x"},
		"close --force=true":  {"close", "ID", "--force=true"},
		"update --claim":      {"update", "ID", "--claim"},
		"create -f FILE":      {"create", "-f", "FILE"},
		"new -f FILE":         {"new", "-f", "FILE"},
		"list --status":       {"list", "--status", "open"},
		"update --assignee":   {"update", "ID", "--assignee", "bob"},
		"update --if-status":  {"update", "ID", "--if-status", "open", "--priority", "1"},
		"show":                {"show", "ID", "--json"},
		"dolt commit":         {"dolt", "commit"},
		"epic status":         {"epic", "status"},
	}
	for name, args := range denied {
		t.Run("denied/"+name, func(t *testing.T) {
			t.Parallel()
			x, shim, _ := newTestExec(t)

			_, err := x.Run(context.Background(), "alice", args)

			require.ErrorIs(t, err, ErrDenied)
			assert.Empty(t, shim.Calls())
			assert.Empty(t, shim.Refusals())
		})
	}
	for name, args := range allowed {
		t.Run("allowed/"+name, func(t *testing.T) {
			t.Parallel()
			x, shim, w := newTestExec(t)

			_, err := x.Run(context.Background(), "alice", args)

			require.NoError(t, err)
			calls := shim.Calls()
			require.Len(t, calls, 1)
			assert.Equal(t, append([]string{"--actor", "alice", "-C", w.Dir}, args...), calls[0].Args)
		})
	}

	t.Run("the error names the token", func(t *testing.T) {
		t.Parallel()
		x, _, _ := newTestExec(t)
		_, err := x.Run(context.Background(), "alice", []string{"close", "ID", "-fq"})
		assert.Contains(t, err.Error(), "-fq")
	})
}

func TestExec_ExitError(t *testing.T) {
	t.Parallel()
	x, shim, _ := newTestExec(t)
	shim.Reply("", "  precondition failed \n", 13)

	out, err := x.Run(context.Background(), "alice", []string{"update", "ID", "--if-status", "open", "--priority", "1"})

	assert.Nil(t, out)
	var exitErr *ExitError
	require.True(t, errors.As(err, &exitErr), "%v", err)
	assert.Equal(t, 13, exitErr.Status)
	assert.Equal(t, "precondition failed", exitErr.Stderr)
	assert.Equal(t, "precondition failed", err.Error())
}

func TestExec_CancelledWhileRunning(t *testing.T) {
	t.Parallel()
	x, shim, _ := newTestExec(t)
	shim.BlockUntilKilled()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := x.Run(ctx, "alice", []string{"list"})
		done <- err
	}()

	require.Eventually(t, func() bool { return len(shim.Calls()) == 1 }, patient, 10*time.Millisecond, "bd never started")
	select {
	case err := <-done:
		t.Fatalf("Run returned before the cancel: %v", err)
	default:
	}
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(patient):
		t.Fatal("Run did not return after the context was cancelled")
	}
}

func TestShimPathIsAbsolute(t *testing.T) {
	t.Parallel()
	assert.True(t, filepath.IsAbs(NewShim(t).Path()))
}
