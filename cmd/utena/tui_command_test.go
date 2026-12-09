package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func tuiEnv(t *testing.T, vars map[string]string, terminal bool) environment {
	t.Helper()
	dir := t.TempDir()
	env := environment{
		lookup: func(name string) (string, bool) {
			v, ok := vars[name]
			return v, ok
		},
		userConfigDir: func() (string, error) { return dir, nil },
		userHomeDir:   func() (string, error) { return dir, nil },
		now:           tuiClock,
	}
	if terminal {
		env.isTerminal = func() bool { return true }
	}
	return env
}

func workServer(t *testing.T, status int, hits *atomic.Int64, headers *[]http.Header) *api.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if headers != nil {
			*headers = append(*headers, r.Header.Clone())
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"items":[{"id":"ut-t1","title":"A task","type":"task","status":"open","projects":["demo"],"after":["ut-pz"]}],"waiting_on":[{"id":"ut-pz","title":"Waiting","type":"gate","status":"open","await_type":"pause","tags":[],"projects":[],"after":[]}]}`))
		} else {
			_, _ = w.Write([]byte(`{"error":{"category":"unavailable","message":"the work database is down"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return api.NewClient(srv.URL, srv.Client(), 5*time.Second, 5*time.Second)
}

func runTUICommand(env environment, client *api.Client, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	svc := testServicesOn(&rex.FakeRunner{}, &workspace.FakeFiles{}, client)
	code := runWithEnvironment(context.Background(), append([]string{"tui"}, args...), &stdout, &stderr, svc, env)
	return code, stdout.String(), stderr.String()
}

func TestTUICommand_NeedsATerminalAndSaysSoBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		vars     map[string]string
		terminal bool
	}{
		{"no terminal", nil, false},
		{"TERM=dumb", map[string]string{"TERM": "dumb"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var hits atomic.Int64
			code, stdout, stderr := runTUICommand(tuiEnv(t, tt.vars, tt.terminal), workServer(t, http.StatusOK, &hits, nil))
			equal(t, 2, code)
			equal(t, "", stdout)
			equal(t, "utena: tui: needs a terminal\n", stderr)
			equal(t, int64(0), hits.Load())
		})
	}
}

func TestTUICommand_RefusesJSONTheCallerFlagsAndArguments(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--json"}, {"-w", "ws", "--as", "agent"}, {"--as", "agent"}, {"-p", "demo"}, {"extra"}} {
		var hits atomic.Int64
		code, stdout, stderr := runTUICommand(tuiEnv(t, nil, true), workServer(t, http.StatusOK, &hits, nil), args...)
		equal(t, 2, code, args)
		equal(t, "", stdout, args)
		if !strings.HasPrefix(stderr, "utena: ") {
			t.Errorf("%v: %q", args, stderr)
		}
		equal(t, int64(0), hits.Load(), args)
	}
}

func TestTUICommand_SetupFailsAsWorkLsDoes(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	var lsOut, lsErr bytes.Buffer
	svc := testServicesOn(&rex.FakeRunner{}, &workspace.FakeFiles{}, unset())
	env := tuiEnv(t, nil, true)
	tuiCode := runWithEnvironment(context.Background(), []string{"tui"}, &stdout, &stderr, svc, env)
	lsCode := runWithEnvironment(context.Background(), []string{"work", "ls"}, &lsOut, &lsErr, svc, env)
	equal(t, lsCode, tuiCode)
	equal(t, lsErr.String(), stderr.String())
	if tuiCode == 0 {
		t.Error("an unset client must not open the screen")
	}

	var hits atomic.Int64
	code, _, errText := runTUICommand(env, workServer(t, http.StatusServiceUnavailable, &hits, nil))
	lsCode, _, lsText := runTUILs(env, workServer(t, http.StatusServiceUnavailable, &hits, nil))
	equal(t, lsCode, code)
	if !strings.HasPrefix(errText, "utena: tui: ") || strings.TrimPrefix(errText, "utena: tui: ") != strings.TrimPrefix(lsText, "utena: work ls: ") {
		t.Errorf("tui says %q, work ls says %q", errText, lsText)
	}
}

func runTUILs(env environment, client *api.Client) (int, string, string) {
	var stdout, stderr bytes.Buffer
	svc := testServicesOn(&rex.FakeRunner{}, &workspace.FakeFiles{}, client)
	code := runWithEnvironment(context.Background(), []string{"work", "ls"}, &stdout, &stderr, svc, env)
	return code, stdout.String(), stderr.String()
}

func tuiSetupFor(t *testing.T, env environment, client *api.Client) (*tuiModel, error) {
	t.Helper()
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	return tuiSetup(cmd, &bytes.Buffer{}, client, env)
}

func TestTUISetup_IsTheOwnerWhateverTheCallerVariablesSay(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	var headers []http.Header
	client := workServer(t, http.StatusOK, &hits, &headers)
	env := tuiEnv(t, map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "agent"}, true)
	m, err := tuiSetupFor(t, env, client)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, int64(2), hits.Load())
	equal(t, 2, len(headers))
	equal(t, "", headers[0].Get(api.CallerHeader))
	equal(t, "", headers[1].Get(api.CallerHeader))
	equal(t, 0, len(m.data.waits))
	equal(t, 1, len(m.data.working))
	equal(t, kindPaused, m.data.working[0].kind)

	half := tuiEnv(t, map[string]string{"UTENA_WORKSPACE": "ws"}, true)
	if _, err := tuiSetupFor(t, half, client); err != nil {
		t.Errorf("one variable alone must be ignored too: %v", err)
	}
}

func TestTUISetup_ReadsTheThemeAndNoColorAndWritesNothing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`{"base":"light","tokens":{"accent":"#112233","nope":"#fff"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int64
	client := workServer(t, http.StatusOK, &hits, nil)

	m, err := tuiSetupFor(t, tuiEnv(t, map[string]string{"UTENA_THEME": bad}, true), client)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(m.warning, "bad.json: not valid theme JSON") || !strings.HasSuffix(m.warning, "; using the default theme") {
		t.Errorf("warning %q", m.warning)
	}
	equal(t, "", m.opts.theme.Base)

	m, err = tuiSetupFor(t, tuiEnv(t, map[string]string{"UTENA_THEME": good, "NO_COLOR": "1"}, true), client)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "good.json: 1 values ignored", m.warning)
	equal(t, "light", m.opts.theme.Base)
	equal(t, true, m.opts.noColor)

	m, err = tuiSetupFor(t, tuiEnv(t, map[string]string{"UTENA_THEME": filepath.Join(dir, "missing.json")}, true), client)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "", m.warning)
	equal(t, false, m.opts.noColor)

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, 2, len(entries))
}
