package main

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestServer_BadSettingExitsTwoNamingIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		vars map[string]string
		args []string
		want string
	}{
		{"missing database url", nil, nil, "server.database_url"},
		{"bad log level", map[string]string{"UTENA_DATABASE_URL": "postgres://x", "UTENA_LOG_LEVEL": "loud"}, nil, "server.log_level"},
		{"bad database log level", map[string]string{"UTENA_DATABASE_URL": "postgres://x"}, []string{"--database-log-level", "loud"}, "server.database_log_level"},
		{"bad database timeout", map[string]string{"UTENA_DATABASE_URL": "postgres://x", "UTENA_DATABASE_TIMEOUT": "soon"}, nil, "server.database_timeout"},
		{"zero shutdown timeout", map[string]string{"UTENA_DATABASE_URL": "postgres://x"}, []string{"--shutdown-timeout", "0s"}, "server.shutdown_timeout"},
		{"bad permissions", map[string]string{"UTENA_DATABASE_URL": "postgres://x"}, []string{"--permissions", "bogus"}, "server.permissions"},
		{"bad listen", map[string]string{"UTENA_DATABASE_URL": "postgres://x", "UTENA_LISTEN": "nope"}, nil, "server.listen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, _, stderr := runWithEnv(t, envWith(t, tt.vars), append([]string{"server"}, tt.args...)...)

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, tt.want)
		})
	}
}

func TestServer_UndecodableConfigFileExitsOne(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "c.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"mystery":1}`), 0o600))

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path}), "server")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, path)
}

func TestServer_UnreachableDatabaseExitsOneBeforeListening(t *testing.T) {
	t.Parallel()
	const dead = "127.0.0.1:1"
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		"UTENA_DATABASE_URL": "postgres://u:p@" + dead + "/d?sslmode=disable",
		"UTENA_LISTEN":       taken.Addr().String(),
		"UTENA_TOKEN":        testsupport.Token,
	}), "server")

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "ping database")
	assert.NotContains(t, stderr, "listen:")
}

func TestServer_DatabaseThatCannotBeReachedExitsOneWithinTheTimeout(t *testing.T) {
	t.Parallel()
	var databaseValue string
	testsupport.OnDialect(t, testsupport.NewDB(t), testsupport.Arms{
		Postgres: func(t testing.TB) { databaseValue = "postgres://u:p@" + testsupport.HangingListener(t) + "/d" },
		SQLite: func(t testing.TB) {
			file := filepath.Join(t.TempDir(), "file")
			require.NoError(t, os.WriteFile(file, nil, 0o600))
			databaseValue = file + "/sub/record.db"
		},
	})
	db := testsupport.SettingFor(t, databaseValue)

	start := time.Now()
	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		db.Env:                   db.Value,
		"UTENA_DATABASE_TIMEOUT": "300ms",
		"UTENA_LISTEN":           "127.0.0.1:0",
		"UTENA_TOKEN":            testsupport.Token,
	}), "server")

	assert.Equal(t, 1, code, stderr)
	assert.Less(t, time.Since(start), 300*time.Millisecond+3*time.Second)
}

func TestServer_ConfigSetFileLoadsServesAndStopsOnSigterm(t *testing.T) {
	db := testsupport.SettingFor(t, testsupport.NewDatabaseURL(t))
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := probe.Addr().String()
	require.NoError(t, probe.Close())
	path := filepath.Join(t.TempDir(), "c.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"listen":"`+addr+`","`+db.Key+`":"`+db.Value+`","shutdown_timeout":"1s"}}`), 0o600))
	env := envWith(t, map[string]string{"UTENA_CONFIG": path})
	code, _, stderr := runWithEnv(t, env, "config", "set", "server", "http://somewhere")
	require.Equal(t, 0, code, stderr)
	withStdin := env
	withStdin.stdin = strings.NewReader(testsupport.Token + "\n")
	code, _, stderr = runWithEnv(t, withStdin, "config", "set", "token")
	require.Equal(t, 0, code, stderr)

	type result struct {
		code   int
		stderr string
	}
	done := make(chan result, 1)
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	go func() {
		c, _, stderr := runWithEnv(t, env, "server")
		done <- result{c, stderr}
	}()
	require.Eventually(t, func() bool {
		resp, err := (&http.Client{Transport: transport}).Get("http://" + addr + "/healthz")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == 200
	}, testsupport.PatientTimeout, 20*time.Millisecond)
	client, err := api.NewTokenClient("http://"+addr, testsupport.Token, transport)
	require.NoError(t, err)
	hostResp := func(method, path, body string) (int, string) {
		req, err := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
		require.NoError(t, err)
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(data)
	}
	status, body := hostResp(http.MethodPost, "/hosts", `{"name":"box","endpoint":"unix:///box.sock"}`)
	require.Equal(t, http.StatusCreated, status, body)
	status, body = hostResp(http.MethodGet, "/hosts/box/projects", "")
	assert.Equal(t, http.StatusOK, status, body)
	assert.JSONEq(t, `{"projects":[]}`, body)
	status, body = hostResp(http.MethodPost, "/workspaces", `{"name":"demo","host":"box"}`)
	require.Equal(t, http.StatusCreated, status, body)
	status, body = hostResp(http.MethodGet, "/workspaces/demo/goals", "")
	assert.Equal(t, http.StatusOK, status, body)
	assert.JSONEq(t, `{"goals":[]}`, body)
	transport.CloseIdleConnections()
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case r := <-done:
		assert.Equal(t, 0, r.code, r.stderr)
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("server did not stop")
	}
}

func TestServer_SigtermWithAStuckRequestExitsOneAfterTheShutdownTimeout(t *testing.T) {
	dbPath := testsupport.NewDatabaseURL(t)
	dbURL, err := url.Parse(dbPath)
	require.NoError(t, err)
	value := dbPath
	var hold func()
	var stuck func() bool
	testsupport.OnDialect(t, testsupport.NewDB(t), testsupport.Arms{
		Postgres: func(t testing.TB) {
			forwarder := testsupport.NewForwarder(t, dbURL.Host)
			dbURL.Host = forwarder.Addr
			value = dbURL.String()
			hold = forwarder.Stall
			stuck = func() bool { return forwarder.Held() > 0 }
		},
		SQLite: func(t testing.TB) {
			var from time.Time
			hold = func() {
				from = time.Now()
				testsupport.HoldWriteLock(t, dbPath)
			}
			stuck = func() bool { return time.Since(from) > 300*time.Millisecond }
		},
	})
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := probe.Addr().String()
	require.NoError(t, probe.Close())
	db := testsupport.SettingFor(t, value)
	env := envWith(t, map[string]string{
		db.Env:                   db.Value,
		"UTENA_LISTEN":           addr,
		"UTENA_DATABASE_TIMEOUT": "30s",
		"UTENA_SHUTDOWN_TIMEOUT": "300ms",
		"UTENA_TOKEN":            testsupport.Token,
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
	require.Eventually(t, func() bool {
		resp, err := http.Get("http://" + addr + "/healthz")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == 200
	}, testsupport.PatientTimeout, 20*time.Millisecond)

	hold()
	go func() {
		req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/hosts", strings.NewReader(`{"name":"box","endpoint":"unix:///box.sock"}`))
		if err != nil {
			return
		}
		resp, err := testsupport.HTTPClient("http://" + addr).Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	require.Eventually(t, stuck, testsupport.PatientTimeout, 10*time.Millisecond)

	begin := time.Now()
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case r := <-done:
		assert.Equal(t, 1, r.code, r.stderr)
		assert.Contains(t, r.stderr, "shutdown")
		assert.GreaterOrEqual(t, time.Since(begin), 300*time.Millisecond)
		assert.Less(t, time.Since(begin), 300*time.Millisecond+3*time.Second)
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("server did not stop")
	}
}
