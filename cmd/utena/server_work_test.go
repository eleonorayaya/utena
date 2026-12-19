package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type runningServer struct {
	addr string
	done chan serverResult
}

type serverResult struct {
	code   int
	stderr string
}

func startServer(t *testing.T, vars map[string]string) (*runningServer, *sidecar) {
	t.Helper()
	addr := freeAddr(t)
	db := testsupport.SettingFor(t, testsupport.NewDatabaseURL(t))
	all := map[string]string{db.Env: db.Value, "UTENA_LISTEN": addr, "UTENA_TOKEN": testsupport.Token, "UTENA_SHUTDOWN_TIMEOUT": "1s"}
	for k, v := range vars {
		all[k] = v
	}
	env, side := envWithSidecar(t, all)
	s := &runningServer{addr: addr, done: make(chan serverResult, 1)}
	go func() {
		c, _, stderr := runWithEnv(t, env, "server")
		s.done <- serverResult{c, stderr}
	}()
	return s, side
}

func (s *runningServer) stop(t *testing.T) {
	t.Helper()
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case r := <-s.done:
		assert.Equal(t, 0, r.code, r.stderr)
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("server did not stop")
	}
}

func (s *runningServer) call(t *testing.T, path string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+s.addr+path, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+testsupport.Token)
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func TestServer_WorkRoutesGoToBdServeAndNeverForkBd(t *testing.T) {
	s, side := startServer(t, nil)
	require.Eventually(t, func() bool { return get(t, "http://"+s.addr+"/healthz", "") == 200 }, testsupport.PatientTimeout, 20*time.Millisecond)

	status, body := s.call(t, "/work")

	assert.Equal(t, http.StatusOK, status, body)
	assert.True(t, side.saw("GET /issues"), "the list reached bd serve: %v", side.fake.Requests())
	assert.Positive(t, side.fake.Probes())
	s.stop(t)
}

func TestServer_HealthzStaysOkAndReportsTheSidecarInTheBodyWhileItIsNotReady(t *testing.T) {
	s, side := startServer(t, nil)
	require.Eventually(t, func() bool { return get(t, "http://"+s.addr+"/healthz", "") == 200 }, testsupport.PatientTimeout, 20*time.Millisecond)

	side.ready.Store(http.StatusServiceUnavailable)
	status, body := s.call(t, "/healthz")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"work":{"status":"unavailable"`)
	assert.Contains(t, body, "bd serve at "+side.addr())

	status, body = s.call(t, "/work")
	assert.Equal(t, http.StatusOK, status, body)

	side.ready.Store(http.StatusOK)
	status, body = s.call(t, "/healthz")
	assert.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"status":"ok"}`, body)
	s.stop(t)
}

func TestServer_HealthzStaysOkWithinTheBoundWhenTheSidecarNeverAnswers(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, config.EnsureWorkToken(dir))
	s, _ := startServer(t, map[string]string{"UTENA_WORK_DIR": dir, "UTENA_WORK_SERVE_ADDR": testsupport.HangingListener(t), "UTENA_WORK_TIMEOUT": "60s"})
	require.Eventually(t, func() bool { return get(t, "http://"+s.addr+"/hosts", "Bearer "+testsupport.Token) == 200 }, testsupport.PatientTimeout, 20*time.Millisecond)

	start := time.Now()
	status, body := s.call(t, "/healthz")

	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"work":{"status":"unavailable"`)
	assert.Less(t, time.Since(start), 4*time.Second)
	s.stop(t)
}

func TestServer_ASidecarThatIsGoneGivesWorkRoutes503NamingItWhileHealthzStaysOk(t *testing.T) {
	s, side := startServer(t, nil)
	require.Eventually(t, func() bool { return get(t, "http://"+s.addr+"/healthz", "") == 200 }, testsupport.PatientTimeout, 20*time.Millisecond)
	side.fake.Close()

	status, body := s.call(t, "/work")
	assert.Equal(t, http.StatusServiceUnavailable, status, body)
	assert.Contains(t, body, "bd serve at "+side.addr())
	assert.Contains(t, body, "is the sidecar running?")
	status, body = s.call(t, "/healthz")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, "bd serve at "+side.addr())
	s.stop(t)
}

func TestServer_AMissingTokenFileIsReportedByHealthzAndWorkStartsAgainOnceItExists(t *testing.T) {
	dir := t.TempDir()
	s, _ := startServer(t, map[string]string{"UTENA_WORK_DIR": dir})
	require.Eventually(t, func() bool { return get(t, "http://"+s.addr+"/hosts", "Bearer "+testsupport.Token) == 200 }, testsupport.PatientTimeout, 20*time.Millisecond)

	status, body := s.call(t, "/healthz")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"work":{"status":"unavailable"`)
	assert.Contains(t, body, "is not ready")
	assert.NotContains(t, body, dir, "the unauthenticated body does not name the token file")
	status, body = s.call(t, "/work")
	assert.Equal(t, http.StatusServiceUnavailable, status, body)
	assert.NotContains(t, body, dir)

	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".beads"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".beads", "serve-token"), []byte(strings.Repeat("c", 64)+"\n"), 0o600))
	status, body = s.call(t, "/healthz")
	assert.Equal(t, http.StatusOK, status, body)
	assert.JSONEq(t, `{"status":"ok"}`, body)
	s.stop(t)
}

func TestServer_WithoutAServeAddressExitsTwoNamingTheKeyBeforeTheDatabase(t *testing.T) {
	t.Parallel()
	env := envWith(t, map[string]string{
		"UTENA_DATABASE_URL":    "postgres://u:p@127.0.0.1:1/d?sslmode=disable",
		"UTENA_TOKEN":           testsupport.Token,
		"UTENA_WORK_SERVE_ADDR": "",
	})

	code, _, stderr := runWithEnv(t, env, "server")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "work.serve_addr")
	assert.NotContains(t, stderr, "ping database")
}

func TestServer_ANonLoopbackServeAddressExitsTwo(t *testing.T) {
	t.Parallel()
	env := envWith(t, map[string]string{
		"UTENA_DATABASE_URL":    "postgres://u:p@127.0.0.1:1/d?sslmode=disable",
		"UTENA_TOKEN":           testsupport.Token,
		"UTENA_WORK_SERVE_ADDR": "0.0.0.0:31412",
	})

	code, _, stderr := runWithEnv(t, env, "server")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "work.serve_addr")
}
