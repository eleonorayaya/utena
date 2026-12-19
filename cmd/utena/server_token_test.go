package main

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestServer_ATokenThatIsMissingShortOrBadExitsTwoNamingTheEnvironmentAndTheFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		token string
		file  string
		want  string
	}{
		{"none", "", "", "a token is required"},
		{"31 characters", strings.Repeat("a", 31), "", "at least 32"},
		{"31 characters in the file", "", strings.Repeat("a", 31) + "\n", "at least 32"},
		{"interior whitespace", strings.Repeat("a", 20) + " " + strings.Repeat("a", 20), "", "whitespace"},
		{"empty file", "", "\n", "is empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			cfg := filepath.Join(dir, "config.json")
			vars := map[string]string{"UTENA_CONFIG": cfg, "UTENA_DATABASE_URL": "postgres://x"}
			if tt.token != "" {
				vars["UTENA_TOKEN"] = tt.token
			}
			if tt.file != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "token"), []byte(tt.file), 0o600))
			}

			code, _, stderr := runWithEnv(t, envWith(t, vars), "server")

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, tt.want)
			assert.Contains(t, stderr, "UTENA_TOKEN")
			assert.Contains(t, stderr, filepath.Join(dir, "token"))
			if tt.token != "" {
				assert.NotContains(t, stderr, tt.token)
			}
		})
	}
}

func TestServer_TokenAndDatabaseURLAreNotFlags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--token", "secret-value"}, {"--database-url", "postgres://u:secret-value@h/d"}} {
		code, _, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_TOKEN": testsupport.Token}), append([]string{"server"}, args...)...)

		assert.Equal(t, 2, code, args)
		assert.Contains(t, stderr, "unknown flag")
		assert.NotContains(t, stderr, "secret-value")
	}
}

func TestServer_AThirtyTwoCharacterTokenIsAccepted(t *testing.T) {
	t.Parallel()
	const dead = "127.0.0.1:1"

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		"UTENA_DATABASE_URL": "postgres://u:p@" + dead + "/d?sslmode=disable",
		"UTENA_TOKEN":        strings.Repeat("a", 32),
	}), "server")

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "ping database")
}

func freeAddr(t *testing.T) string {
	t.Helper()
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := probe.Addr().String()
	require.NoError(t, probe.Close())
	return addr
}

func get(t *testing.T, url, authorization string) int {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
	require.NoError(t, err)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestServer_StartsWithOnlyTheEnvironmentTokenAndNoConfigDirectoryAndTrimsIt(t *testing.T) {
	addr := freeAddr(t)
	db := testsupport.SettingFor(t, testsupport.NewDatabaseURL(t))
	side := newSidecar(t).vars()
	env := environment{
		lookup: func(name string) (string, bool) {
			vars := map[string]string{
				"UTENA_WORK_DIR":           side["UTENA_WORK_DIR"],
				"UTENA_WORK_SERVE_ADDR":    side["UTENA_WORK_SERVE_ADDR"],
				db.Env:                     db.Value,
				"UTENA_LISTEN":             addr,
				"UTENA_TOKEN":              testsupport.Token + "\r\n",
				"UTENA_LOG_LEVEL":          "debug",
				"UTENA_DATABASE_LOG_LEVEL": "debug",
				"UTENA_SHUTDOWN_TIMEOUT":   "1s",
			}
			v, ok := vars[name]
			return v, ok
		},
		userConfigDir: func() (string, error) { return "", errors.New("no config directory") },
		userHomeDir:   func() (string, error) { return t.TempDir(), nil },
	}
	type result struct {
		code   int
		stderr string
	}
	done := make(chan result, 1)
	go func() {
		c, _, stderr := runWithEnv(t, env, "server")
		done <- result{c, stderr}
	}()
	require.Eventually(t, func() bool { return get(t, "http://"+addr+"/healthz", "") == 200 }, testsupport.PatientTimeout, 20*time.Millisecond)
	assert.Equal(t, 401, get(t, "http://"+addr+"/.well-known/oauth-protected-resource", ""))

	assert.Equal(t, 401, get(t, "http://"+addr+"/hosts", ""))
	assert.Equal(t, 401, get(t, "http://"+addr+"/hosts", "Bearer "+strings.Repeat("x", 32)))
	assert.Equal(t, 200, get(t, "http://"+addr+"/hosts", "Bearer "+testsupport.Token))
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case r := <-done:
		assert.Equal(t, 0, r.code, r.stderr)
		assert.NotContains(t, r.stderr, testsupport.Token)
		assert.NotContains(t, r.stderr, strings.Repeat("x", 32))
		assert.Contains(t, r.stderr, "request rejected")
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("server did not stop")
	}
}

func TestServer_AFileTokenWithATrailingNewlineAuthenticatesAClientWithout(t *testing.T) {
	addr := freeAddr(t)
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "token"), []byte(testsupport.Token+"\r\n"), 0o600))
	db := testsupport.SettingFor(t, testsupport.NewDatabaseURL(t))
	env := envWith(t, map[string]string{
		"UTENA_CONFIG":           cfg,
		db.Env:                   db.Value,
		"UTENA_LISTEN":           addr,
		"UTENA_SHUTDOWN_TIMEOUT": "1s",
	})
	type result struct {
		code   int
		stderr string
	}
	done := make(chan result, 1)
	go func() {
		c, _, stderr := runWithEnv(t, env, "server")
		done <- result{c, stderr}
	}()
	require.Eventually(t, func() bool { return get(t, "http://"+addr+"/healthz", "") == 200 }, testsupport.PatientTimeout, 20*time.Millisecond)

	assert.Equal(t, 200, get(t, "http://"+addr+"/hosts", "Bearer "+testsupport.Token))
	assert.Equal(t, 401, get(t, "http://"+addr+"/hosts", "Bearer "+testsupport.Token+"x"))
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case r := <-done:
		assert.Equal(t, 0, r.code, r.stderr)
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("server did not stop")
	}
}
