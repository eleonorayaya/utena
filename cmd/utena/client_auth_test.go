package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingServer struct {
	*httptest.Server
	mu      sync.Mutex
	headers []string
}

func (c *countingServer) seen() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.headers...)
}

func newCountingServer(t *testing.T, status int, body string) *countingServer {
	t.Helper()
	c := &countingServer{}
	c.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.headers = append(c.headers, r.Header.Get("Authorization"))
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(c.Close)
	return c
}

func clientEnv(t *testing.T, serverURL string, vars map[string]string) (environment, string) {
	t.Helper()
	dir := t.TempDir()
	body := "{}"
	if serverURL != "" {
		body = `{"client":{"server":"` + serverURL + `"}}`
	}
	cfg := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(cfg, []byte(body), 0o600))
	all := map[string]string{"UTENA_CONFIG": cfg}
	for k, v := range vars {
		all[k] = v
	}
	return envWith(t, all), dir
}

const (
	noTokenMessage  = "utena: no token is set; set it with utena config set token\n"
	insecureMessage = "client.server must be https unless it is a loopback address: the token would travel in clear"
	rejectedMessage = "the utena server rejected the token; set it with utena config set token"
)

func TestClient_NoTokenExitsTwoWithTheHintAndSendsNothing(t *testing.T) {
	t.Parallel()
	srv := newCountingServer(t, 200, `{"repos":[],"hosts":[]}`)
	env, _ := clientEnv(t, srv.URL, nil)

	code, _, stderr := runRepoOn(newServerClient(env), "ls")
	assert.Equal(t, 2, code)
	assert.Equal(t, noTokenMessage, stderr)

	code, _, stderr = runWithEnv(t, env, "host", "ls")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "no token is set; set it with utena config set token")

	assert.Empty(t, srv.seen())
}

func TestClient_MissingServerComesBeforeAMissingToken(t *testing.T) {
	t.Parallel()
	env, _ := clientEnv(t, "", nil)

	code, _, stderr := runRepoOn(newServerClient(env), "ls")
	assert.Equal(t, 2, code)
	assert.Equal(t, noServerMessage, stderr)

	code, _, stderr = runWithEnv(t, env, "host", "ls")
	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, "client.server is not set")
}

func TestClient_PlainHTTPToARemoteHostExitsTwoAndNothingIsSent(t *testing.T) {
	t.Parallel()
	env, _ := clientEnv(t, "http://record.example.com:7400", map[string]string{"UTENA_TOKEN": testsupportToken})

	code, _, stderr := runRepoOn(newServerClient(env), "ls")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, insecureMessage)

	code, _, stderr = runWithEnv(t, env, "host", "ls")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, insecureMessage)

	code, _, _ = runWithEnv(t, env, "config", "set", "server", "http://record.example.com:7400")
	assert.Equal(t, 0, code)
}

func TestClient_HTTPSToARemoteHostIsAccepted(t *testing.T) {
	t.Parallel()
	env, _ := clientEnv(t, "https://record.example.com", map[string]string{"UTENA_TOKEN": testsupportToken})

	assert.NoError(t, newServerClient(env).Configured())
}

func TestClient_ATokenFromTheFileWithATrailingNewlineIsSentWithoutIt(t *testing.T) {
	t.Parallel()
	srv := newCountingServer(t, 200, `{"repos":[],"hosts":[]}`)
	env, dir := clientEnv(t, srv.URL, nil)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "token"), []byte(testsupportToken+"\r\n"), 0o600))

	code, _, stderr := runRepoOn(newServerClient(env), "ls")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = runWithEnv(t, env, "host", "ls")
	assert.Equal(t, 0, code, stderr)

	assert.Equal(t, []string{"Bearer " + testsupportToken, "Bearer " + testsupportToken}, srv.seen())
}

func TestClient_TheEnvironmentTokenWinsOverTheFile(t *testing.T) {
	t.Parallel()
	srv := newCountingServer(t, 200, `{"repos":[]}`)
	env, dir := clientEnv(t, srv.URL, map[string]string{"UTENA_TOKEN": "from-environment\n"})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "token"), []byte("from-file\n"), 0o600))

	code, _, stderr := runRepoOn(newServerClient(env), "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"Bearer from-environment"}, srv.seen())
}

func TestClient_ABadTokenFileExitsTwoWithoutEchoingIt(t *testing.T) {
	t.Parallel()
	srv := newCountingServer(t, 200, `{"repos":[]}`)
	env, dir := clientEnv(t, srv.URL, nil)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "token"), []byte("secret value\n"), 0o600))

	code, _, stderr := runRepoOn(newServerClient(env), "ls")

	assert.Equal(t, 2, code)
	assert.NotContains(t, stderr, "secret")
	assert.Empty(t, srv.seen())
}

func TestClient_A401FromTheServiceExitsFourWithTheHint(t *testing.T) {
	t.Parallel()
	srv := newCountingServer(t, 401, "<html>proxy says no</html>")
	env, _ := clientEnv(t, srv.URL, map[string]string{"UTENA_TOKEN": testsupportToken})

	for _, args := range [][]string{{"ls"}, {"add", "a", "/b"}, {"rm", "a"}} {
		code, stdout, stderr := runRepoOn(newServerClient(env), args...)
		assert.Equal(t, 4, code, args)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, rejectedMessage)
	}

	code, _, stderr := runWithEnv(t, env, "host", "ls")
	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, rejectedMessage)
}
