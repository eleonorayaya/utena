package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/norex"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

var knownHosts = map[string]string{
	"sock":   "unix:///x/r.sock",
	"h":      "h",
	"host-a": "hostA",
	"host-b": "hostB",
}

const testsupportToken = "tttttttttttttttttttttttttttttttt"

var sharedConfig string

func fakeHandler(hosts map[string]string, hits *atomic.Int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		name, ok := strings.CutPrefix(r.URL.Path, "/hosts/")
		endpoint, known := hosts[name]
		if r.Method != http.MethodGet || !ok || !known {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(apperror.Body{Error: apperror.Detail{Category: apperror.NotFound, Message: "no such host"}})
			return
		}
		_ = json.NewEncoder(w).Encode(api.HostResponse{Host: api.Host{Name: name, Endpoint: endpoint}})
	})
}

func writeConfig(dir, body string) (string, error) {
	path := filepath.Join(dir, "config.json")
	return path, os.WriteFile(path, []byte(body), 0o600)
}

func TestMain(m *testing.M) {
	srv := httptest.NewServer(fakeHandler(knownHosts, nil))
	dir, err := os.MkdirTemp("", "utena-cmd-test-")
	if err != nil {
		panic(err)
	}
	sharedConfig, err = writeConfig(dir, `{"client":{"server":"`+srv.URL+`"}}`)
	if err != nil {
		panic(err)
	}
	code := norex.Run(m)
	srv.Close()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func configEnv(path string) environment {
	return environment{
		lookup: func(name string) (string, bool) {
			if name == "UTENA_CONFIG" {
				return path, true
			}
			if name == "UTENA_TOKEN" {
				return testsupportToken, true
			}
			return "", false
		},
		userConfigDir: func() (string, error) { return "", os.ErrNotExist },
		userHomeDir:   func() (string, error) { return os.TempDir(), nil },
	}
}

func testEnv() environment { return configEnv(sharedConfig) }

func testServices(runner *rex.FakeRunner, files workspace.Files) services {
	return testServicesOn(runner, files, unset())
}

func runApp(ctx context.Context, env environment, runner *rex.FakeRunner, files workspace.Files, args ...string) (int, string, string) {
	return runAppOn(ctx, env, unset(), runner, files, args...)
}
