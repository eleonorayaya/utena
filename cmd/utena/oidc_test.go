package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/oidc"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/session"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const loginHint = "session expired or rejected; run utena login"

type oidcCase struct {
	t    *testing.T
	p    *oidc.FakeProvider
	srv  *countingServer
	env  environment
	dir  string
	path string
}

func newOIDCCase(t *testing.T, status int, vars map[string]string) *oidcCase {
	t.Helper()
	srv := newCountingServer(t, status, `{"repos":[],"hosts":[]}`)
	p := oidc.NewFakeProvider(t, srv.URL+"/api")
	all := map[string]string{"UTENA_TIMEOUT": "3s"}
	for k, v := range vars {
		all[k] = v
	}
	env, dir := clientEnv(t, srv.URL, all)
	env.provider = p.Client()
	cache := t.TempDir()
	env.userCacheDir = func() (string, error) { return cache, nil }
	return &oidcCase{t: t, p: p, srv: srv, env: env, dir: dir, path: filepath.Join(cache, "utena", "oidc.json")}
}

func (c *oidcCase) store() *session.Store {
	return session.NewStore(c.path, filepath.Join(c.dir, "oidc.json"))
}

func (c *oidcCase) writeRaw(content string) {
	c.t.Helper()
	require.NoError(c.t, os.MkdirAll(filepath.Dir(c.path), 0o700))
	require.NoError(c.t, os.WriteFile(c.path, []byte(content), 0o600))
}

func (c *oidcCase) writeSession(access string, expires time.Duration, refresh string) {
	c.t.Helper()
	require.NoError(c.t, c.store().Write(session.Session{
		Issuer: c.p.URL, Audience: c.p.Audience, ClientID: oidc.FakeClientID,
		AccessToken: access, AccessExpires: time.Now().Add(expires), RefreshToken: refresh,
	}))
}

func (c *oidcCase) run(args ...string) (int, string, string) {
	c.t.Helper()
	return runWithEnv(c.t, c.env, args...)
}

func TestClient_ASessionForTheConfiguredServerSendsTheSessionTokenAndNeverTheSharedToken(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TOKEN": testsupportToken})
	c.writeSession("session-access", time.Hour, "r")

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = c.run("host", "ls")
	assert.Equal(t, 0, code, stderr)

	assert.Equal(t, []string{"Bearer session-access", "Bearer session-access"}, c.srv.seen())
	assert.Empty(t, c.p.Refreshes())
}

func TestClient_ASessionForAnotherServerIsIgnoredAndTheTokenPathIsUnchanged(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TOKEN": testsupportToken})
	other := newCountingServer(t, 200, `{"repos":[],"hosts":[]}`)
	c.writeSession("session-access", time.Hour, "r")
	require.NoError(t, writeConfigFile(filepath.Join(c.dir, "config.json"), `{"client":{"server":"`+other.URL+`"}}`))

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"Bearer " + testsupportToken}, other.seen())
	assert.Empty(t, c.srv.seen())
}

func TestClient_ASessionForAnotherServerWithNoTokenExitsTwoWithTheLoginHint(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, nil)
	other := newCountingServer(t, 200, `{"repos":[],"hosts":[]}`)
	c.writeSession("session-access", time.Hour, "r")
	require.NoError(t, writeConfigFile(filepath.Join(c.dir, "config.json"), `{"client":{"server":"`+other.URL+`"}}`))

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")

	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "no token is set; set it with utena config set token or run utena login for "+other.URL)
	assert.Empty(t, other.seen())
	assert.Empty(t, c.srv.seen())
}

func TestClient_ASessionInTheOldConfigDirIsUsedAndMovedToTheCacheDir(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, nil)
	old := filepath.Join(c.dir, "oidc.json")
	require.NoError(t, session.NewStore(old, "").Write(session.Session{
		Issuer: c.p.URL, Audience: c.p.Audience, ClientID: oidc.FakeClientID,
		AccessToken: "old-session", AccessExpires: time.Now().Add(time.Hour), RefreshToken: "r",
	}))

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"Bearer old-session"}, c.srv.seen())
	assert.FileExists(t, c.path)
	assert.NoFileExists(t, old)
}

func TestClient_APlainHTTPServerToARemoteHostIsStillRefusedWithASession(t *testing.T) {
	t.Parallel()
	env, dir := clientEnv(t, "http://record.example.test:7400", map[string]string{"UTENA_TOKEN": testsupportToken})
	require.NoError(t, session.NewStore(filepath.Join(dir, "oidc.json"), "").Write(session.Session{
		Issuer: "https://idp.example.test", Audience: "http://record.example.test:7400/api", ClientID: "c",
		AccessToken: "a", AccessExpires: time.Now().Add(time.Hour), RefreshToken: "r",
	}))

	code, _, stderr := runRepoOn(newUtenaClient(env), "ls")

	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, insecureMessage)
}

func TestClient_AMalformedSessionFileExitsFourOnEveryPathAndTheTokenIsNotUsed(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"not json":      "{",
		"a missing key": `{"issuer":"https://idp.example.test","audience":"http://x.example.test"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newOIDCCase(t, 200, map[string]string{"UTENA_TOKEN": testsupportToken})
			c.writeRaw(content)

			code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")
			assert.Equal(t, 4, code)
			assert.Contains(t, stderr, "session file "+c.path)
			assert.Contains(t, stderr, "run utena login")
			code, _, stderr = c.run("host", "ls")
			assert.Equal(t, 4, code)
			assert.Contains(t, stderr, "run utena login")

			assert.Empty(t, c.srv.seen())
		})
	}
}

func TestClient_A401WithASessionExitsFourWithTheLoginHintAndCausesNoRefresh(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 401, nil)
	c.writeSession("session-access", time.Hour, c.p.IssueRefreshToken())

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")
	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, loginHint)
	code, _, stderr = c.run("host", "ls")
	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, loginHint)

	assert.Empty(t, c.p.Refreshes())
}

func TestClient_InvalidGrantExitsFourWithTheLoginHint(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, nil)
	c.writeSession("session-access", -time.Minute, "spent")

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")

	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, loginHint)
	assert.Empty(t, c.srv.seen())
}

func TestClient_AnExpiredSessionTokenIsRefreshedOnceAndTheNewTokenIsSent(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, nil)
	c.writeSession("session-access", 10*time.Second, c.p.IssueRefreshToken())

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = c.run("host", "ls")
	assert.Equal(t, 0, code, stderr)

	seen := c.srv.seen()
	require.Len(t, seen, 2)
	assert.NotEqual(t, "Bearer session-access", seen[0])
	assert.Equal(t, seen[0], seen[1])
	assert.Len(t, c.p.Refreshes(), 1)
	assert.Zero(t, c.p.Replays())
}

func TestClient_AProviderThatHangsEndsTheCallAtTheClientTimeoutWithExitFour(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TIMEOUT": "300ms"})
	c.writeSession("session-access", -time.Minute, c.p.IssueRefreshToken())
	c.p.SetHang(true)

	start := time.Now()
	code, _, _ := runRepoOn(newUtenaClient(c.env), "ls")

	assert.Equal(t, 4, code)
	assert.Less(t, time.Since(start), 5*time.Second)
	unlock, err := c.store().Lock(200 * time.Millisecond)
	require.NoError(t, err)
	unlock()
}

func TestClient_ALockHeldByAnotherProcessEndsTheCallAtTheClientTimeoutWithExitFour(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TIMEOUT": "300ms"})
	c.writeSession("session-access", -time.Minute, c.p.IssueRefreshToken())
	unlock, err := c.store().Lock(time.Second)
	require.NoError(t, err)
	t.Cleanup(unlock)

	code, _, stderr := runRepoOn(newUtenaClient(c.env), "ls")

	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, "locked by another utena process")
	assert.Empty(t, c.p.Refreshes())
}

func TestLogout_RemovesTheSessionAndTheClientIsBackToTheToken(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{"valid": "", "malformed": "{", "missing": "-"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newOIDCCase(t, 200, map[string]string{"UTENA_TOKEN": testsupportToken})
			switch content {
			case "":
				c.writeSession("session-access", time.Hour, "r")
			case "{":
				c.writeRaw(content)
			}

			code, stdout, stderr := c.run("logout")

			assert.Equal(t, 0, code, stderr)
			assert.Empty(t, stdout)
			assert.Empty(t, stderr)
			assert.NoFileExists(t, c.path)
			code, _, stderr = runRepoOn(newUtenaClient(c.env), "ls")
			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, []string{"Bearer " + testsupportToken}, c.srv.seen())
		})
	}
}

func TestLogout_TakesTheLockAndExitsFourWhenItIsHeld(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TIMEOUT": "200ms"})
	c.writeSession("session-access", time.Hour, "r")
	unlock, err := c.store().Lock(time.Second)
	require.NoError(t, err)
	t.Cleanup(unlock)

	code, _, stderr := c.run("logout")

	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, "locked by another utena process")
	assert.FileExists(t, c.path)
}

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

func followURL(t *testing.T, p *oidc.FakeProvider) func(string) error {
	return func(target string) error {
		resp, err := p.Client().Get(target)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}
}

type swapHandler struct{ h atomic.Pointer[http.Handler] }

func (s *swapHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	(*s.h.Load()).ServeHTTP(w, r)
}

type loginWorld struct {
	t    *testing.T
	srv  *httptest.Server
	p    *oidc.FakeProvider
	swap *swapHandler
	env  environment
	dir  string

	mu   sync.Mutex
	seen []loginRequest
}

type loginRequest struct{ path, authorization string }

func newLoginWorld(t *testing.T) *loginWorld {
	t.Helper()
	w := &loginWorld{t: t, swap: &swapHandler{}}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		w.seen = append(w.seen, loginRequest{r.URL.EscapedPath(), r.Header.Get("Authorization")})
		w.mu.Unlock()
		w.swap.ServeHTTP(rw, r)
	}))
	t.Cleanup(w.srv.Close)
	w.p = oidc.NewFakeProvider(t, w.srv.URL+"/api")
	w.env, w.dir = clientEnv(t, w.srv.URL, map[string]string{"UTENA_TOKEN": testsupportToken, "UTENA_TIMEOUT": "3s"})
	w.env.provider = w.p.Client()
	w.env.openURL = followURL(t, w.p)
	w.env.loginWait = 2 * time.Second
	w.serve(w.handler(w.doc()))
	return w
}

func (w *loginWorld) doc() api.ResourceMetadata {
	clientID := oidc.FakeClientID
	return api.ResourceMetadata{
		Resource:               w.p.Audience,
		AuthorizationServers:   []string{w.p.URL},
		BearerMethodsSupported: []string{"header"},
		UtenaClientID:          &clientID,
	}
}

func (w *loginWorld) handler(doc api.ResourceMetadata) http.Handler {
	w.t.Helper()
	logger := testsupport.Logger()
	v, err := oidc.NewVerifier(context.Background(), oidc.Settings{Issuer: w.p.URL, Audience: w.p.Audience, Timeout: 2 * time.Second}, w.p.Client(), time.Now, logger)
	require.NoError(w.t, err)
	c, err := oidc.NewController(doc, logger)
	require.NoError(w.t, err)
	return server.NewAuthHandler(logger, v, c)
}

func (w *loginWorld) serve(h http.Handler) { w.swap.h.Store(&h) }

func (w *loginWorld) setServer(url string) {
	w.t.Helper()
	require.NoError(w.t, writeConfigFile(filepath.Join(w.dir, "config.json"), `{"client":{"server":"`+url+`"}}`))
}

func (w *loginWorld) login(extra ...string) (int, string, string) {
	w.t.Helper()
	code, stdout, stderr, _ := w.loginOnPort(extra...)
	return code, stdout, stderr
}

// loginOnPort runs login on a port that was free a moment ago and returns it. A parallel test
// can take the port between freeLoopbackPort closing it and login binding it; login then exits
// before it sends any request, so the run is repeated on another port.
func (w *loginWorld) loginOnPort(extra ...string) (code int, stdout, stderr string, port int) {
	w.t.Helper()
	for range 5 {
		port = freeLoopbackPort(w.t)
		args := append([]string{"login", "--port", fmt.Sprint(port)}, extra...)
		code, stdout, stderr = runWithEnv(w.t, w.env, args...)
		if !strings.Contains(stderr, "is not free for the login redirect") {
			break
		}
	}
	return code, stdout, stderr, port
}

func (w *loginWorld) sessionPath() string {
	path, _ := config.SessionPaths(filepath.Join(w.dir, "config.json"), w.env.userCacheDir)
	return path
}

func (w *loginWorld) requests() []loginRequest {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]loginRequest(nil), w.seen...)
}

func TestLogin_WithOnlyTheServerSetLearnsTheProviderAndWritesTheSessionSendingNoCredential(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)

	code, stdout, stderr, port := w.loginOnPort()

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "logged in as "+oidc.FakeSubject)
	sess, exists, err := session.NewStore(w.sessionPath(), "").Read()
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, w.p.URL, sess.Issuer)
	assert.Equal(t, w.p.Audience, sess.Audience)
	assert.Equal(t, oidc.FakeClientID, sess.ClientID)
	assert.Equal(t, fmt.Sprintf("http://127.0.0.1:%d/callback", port), w.p.Authorizations()[0].Get("redirect_uri"))
	reqs := w.requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, "/.well-known/oauth-protected-resource", reqs[0].path)
	assert.Empty(t, reqs[0].authorization)
}

func TestLogin_AServerWithAnAudienceWithNoPathOrATrailingSlashLogsIn(t *testing.T) {
	t.Parallel()
	for name, suffix := range map[string]string{"no path": "", "a trailing slash": "/api/"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newLoginWorld(t)
			w.p.Audience = w.srv.URL + suffix
			w.serve(w.handler(w.doc()))

			code, _, stderr := w.login()

			assert.Equal(t, 0, code, stderr)
			assert.FileExists(t, w.sessionPath())
		})
	}
}

func TestLogin_AServerThatPublishesNoClientIDGetsTheDefaultClientID(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	doc := w.doc()
	doc.UtenaClientID = nil
	w.serve(w.handler(doc))
	w.env.loginWait = 300 * time.Millisecond

	code, _, stderr := w.login()

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "no login completed within")
	require.NotEmpty(t, w.p.Authorizations())
	assert.Equal(t, config.DefaultOIDCClientID, w.p.Authorizations()[0].Get("client_id"))
	assert.NoFileExists(t, w.sessionPath())
}

func TestLogin_AServerBehindAProxyThatStripsAPrefixIsFoundByTheSecondRequest(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	real := w.handler(w.doc())
	w.serve(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/prefix/") {
			http.Error(rw, "unauthorized", http.StatusUnauthorized)
			return
		}
		http.StripPrefix("/prefix", real).ServeHTTP(rw, r)
	}))
	w.setServer(w.srv.URL + "/prefix")

	code, _, stderr := w.login()

	assert.Equal(t, 0, code, stderr)
	assert.FileExists(t, w.sessionPath())
	var paths []string
	for _, r := range w.requests() {
		paths = append(paths, r.path)
	}
	assert.Equal(t, []string{"/.well-known/oauth-protected-resource/prefix", "/prefix/.well-known/oauth-protected-resource"}, paths)
}

func TestLogin_AServerWithAPathThatPublishesAtNeitherPathGetsTheNoLoginInformationMessage(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.serve(w.handler(w.doc()))
	w.setServer(w.srv.URL + "/prefix")

	code, _, stderr := w.login()

	assert.Equal(t, 4, code)
	assert.Contains(t, stderr, "publishes no login information")
	assert.NoFileExists(t, w.sessionPath())
}

func TestLogin_AServerThatPublishesNothingExitsFourWithTheLoginMessageNotTheTokenMessage(t *testing.T) {
	t.Parallel()
	tokenMode := server.NewHandler(testsupport.Logger(), testsupport.Token)
	tests := []struct {
		name  string
		serve http.Handler
		want  string
	}{
		{"a token mode or older server", tokenMode, "publishes no login information: it uses a shared token, is an older utena, or its server.oidc_audience is not a URL on this server"},
		{"a server that answers 404", http.NotFoundHandler(), "answered 404"},
		{"a reply that is not JSON", http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("<html>")) }), "read the login information"},
		{"a resource that is not a URL", http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
			_, _ = rw.Write([]byte(`{"resource":"record","authorization_servers":["https://idp.example.test"]}`))
		}), "the server names itself record"},
		{"a redirect to http", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			http.Redirect(rw, r, "http://127.0.0.1:1/x", http.StatusFound)
		}), "answered 302"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newLoginWorld(t)
			w.serve(tt.serve)

			code, _, stderr := w.login()

			assert.Equal(t, 4, code, stderr)
			assert.Contains(t, stderr, tt.want)
			assert.NotContains(t, stderr, "rejected the token")
			assert.NoFileExists(t, w.sessionPath())
			assert.Empty(t, w.p.Authorizations())
			for _, r := range w.requests() {
				assert.Empty(t, r.authorization)
			}
		})
	}
}

func TestLogin_ADocumentTheClientCannotUseExitsFourAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(w *loginWorld, d *api.ResourceMetadata)
		want   string
	}{
		{"a resource on another origin", func(_ *loginWorld, d *api.ResourceMetadata) { d.Resource = "https://other.example.test/api" }, "the server names itself https://other.example.test/api, not"},
		{"two authorization servers", func(w *loginWorld, d *api.ResourceMetadata) {
			d.AuthorizationServers = []string{w.p.URL, "https://idp2.example.test"}
		}, "bad authorization_servers"},
		{"no authorization server", func(_ *loginWorld, d *api.ResourceMetadata) { d.AuthorizationServers = nil }, "bad authorization_servers"},
		{"an http issuer", func(_ *loginWorld, d *api.ResourceMetadata) {
			d.AuthorizationServers = []string{"http://idp.example.test"}
		}, "bad authorization_servers"},
		{"an empty client ID", func(_ *loginWorld, d *api.ResourceMetadata) { empty := ""; d.UtenaClientID = &empty }, "bad utena_client_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newLoginWorld(t)
			doc := w.doc()
			tt.change(w, &doc)
			w.serve(w.handler(doc))

			code, _, stderr := w.login()

			assert.Equal(t, 4, code, stderr)
			assert.Contains(t, stderr, tt.want)
			assert.NoFileExists(t, w.sessionPath())
			assert.Empty(t, w.p.Authorizations())
		})
	}
}

func TestLogin_AnUnreachableServerExitsFour(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.srv.Close()

	code, _, stderr := w.login()

	assert.Equal(t, 4, code, stderr)
	assert.NoFileExists(t, w.sessionPath())
}

func TestLogin_NoServerExitsFourAndAPlainHTTPRemoteServerExitsTwo(t *testing.T) {
	t.Parallel()
	p := oidc.NewFakeProvider(t, "https://record.example.test/api")
	env, _ := clientEnv(t, "", nil)
	env.provider = p.Client()
	code, _, stderr := runWithEnv(t, env, "login")
	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "client.server is not set")

	env, _ = clientEnv(t, "http://record.example.test:7400", nil)
	code, _, stderr = runWithEnv(t, env, "login")
	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, insecureMessage)
}

func TestLogin_PastingTheAddressOnStandardInputLogsIn(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	reader, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	w.env.stdin = reader
	noRedirect := *w.p.Client()
	noRedirect.CheckRedirect = refuseRedirect
	w.env.openURL = func(target string) error {
		go func() {
			resp, err := noRedirect.Get(target)
			if err != nil {
				return
			}
			_ = resp.Body.Close()
			_, _ = io.WriteString(writer, resp.Header.Get("Location")+"\n")
		}()
		return nil
	}

	code, _, stderr := w.login()

	assert.Equal(t, 0, code, stderr)
}

func TestLogin_BadCommandLinesExitTwoAndNothingIsContacted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"the removed issuer flag", []string{"login", "--issuer", "https://idp.example.test"}, "unknown flag"},
		{"the removed audience flag", []string{"login", "--audience", "https://r.example.test"}, "unknown flag"},
		{"the removed client ID flag", []string{"login", "--client-id", "x"}, "unknown flag"},
		{"a bad port", []string{"login", "--port", "70000"}, "--port"},
		{"an argument", []string{"login", "extra"}, "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := newLoginWorld(t)

			code, _, stderr := runWithEnv(t, w.env, tt.args...)

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, tt.want)
			assert.NoFileExists(t, w.sessionPath())
			assert.Empty(t, w.requests())
			assert.Empty(t, w.p.Authorizations())
		})
	}
}

func TestLogin_AProviderThatIsDownExitsFour(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.p.SetFailDiscovery(true)

	code, _, stderr := w.login()

	assert.Equal(t, 4, code, stderr)
	assert.NoFileExists(t, w.sessionPath())
}

func TestClient_AnExistingSessionStillRefreshesAndWorksWhileTheLoginInformationIs401(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.serve(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/.well-known/") {
			http.Error(rw, "unauthorized", http.StatusUnauthorized)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_, _ = rw.Write([]byte(`{"repos":[],"hosts":[]}`))
	}))
	require.NoError(t, session.NewStore(w.sessionPath(), "").Write(session.Session{
		Issuer: w.p.URL, Audience: w.p.Audience, ClientID: oidc.FakeClientID,
		AccessToken: "old", AccessExpires: time.Now().Add(-time.Minute), RefreshToken: w.p.IssueRefreshToken(),
	}))

	code, _, stderr := runRepoOn(newUtenaClient(w.env), "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Len(t, w.p.Refreshes(), 1)
	code, _, stderr = w.login()
	assert.Equal(t, 4, code, stderr)
	_, exists, err := session.NewStore(w.sessionPath(), "").Read()
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestServer_LoginInformationIsPublishedOnlyForAnAbsoluteURLAudience(t *testing.T) {
	t.Parallel()
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	s := config.Server{OIDCIssuer: "https://idp.example.test", OIDCClientID: "utena"}

	s.OIDCAudience = "record"
	c := loginController(s, logger)
	assert.Nil(t, c)
	assert.Contains(t, logs.String(), "login information is not published")

	s.OIDCAudience = "https://h.example.test/api"
	c = loginController(s, logger)
	require.NotNil(t, c)
	assert.Equal(t, []string{"/.well-known/oauth-protected-resource/api", "/.well-known/oauth-protected-resource"}, c.OpenPaths())

	s.OIDCAudience = "https://h.example.test"
	c = loginController(s, logger)
	assert.Equal(t, []string{"/.well-known/oauth-protected-resource"}, c.OpenPaths())
}

func serverEnv(t *testing.T, p *oidc.FakeProvider, vars map[string]string) environment {
	t.Helper()
	all := map[string]string{"UTENA_DATABASE_URL": "postgres://x"}
	for k, v := range vars {
		all[k] = v
	}
	env := envWith(t, all)
	if p != nil {
		env.provider = p.Client()
	}
	return env
}

func TestServer_AuthSettingsThatAreWrongExitTwoNamingTheSetting(t *testing.T) {
	t.Parallel()
	issuer := "https://idp.example.test"
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"a bad mode", map[string]string{"UTENA_AUTH": "saml"}, "server.auth"},
		{"oidc with no issuer", map[string]string{"UTENA_AUTH": "oidc", "UTENA_OIDC_AUDIENCE": "a"}, "server.oidc_issuer"},
		{"oidc with no audience", map[string]string{"UTENA_AUTH": "oidc", "UTENA_OIDC_ISSUER": issuer}, "server.oidc_audience"},
		{"oidc with an http issuer", map[string]string{"UTENA_AUTH": "oidc", "UTENA_OIDC_ISSUER": "http://idp.example.test", "UTENA_OIDC_AUDIENCE": "a"}, "server.oidc_issuer"},
		{"oidc with a bad timeout", map[string]string{"UTENA_AUTH": "oidc", "UTENA_OIDC_ISSUER": issuer, "UTENA_OIDC_AUDIENCE": "a", "UTENA_OIDC_TIMEOUT": "0s"}, "server.oidc_timeout"},
		{"oidc with a token in the environment", map[string]string{"UTENA_AUTH": "oidc", "UTENA_OIDC_ISSUER": issuer, "UTENA_OIDC_AUDIENCE": "a", "UTENA_TOKEN": strings.Repeat("a", 32)}, "a token must not be set"},
		{"token mode with an issuer", map[string]string{"UTENA_TOKEN": strings.Repeat("a", 32), "UTENA_OIDC_ISSUER": issuer}, "server.oidc_issuer"},
		{"token mode with an audience", map[string]string{"UTENA_TOKEN": strings.Repeat("a", 32), "UTENA_OIDC_AUDIENCE": "a"}, "server.oidc_audience"},
		{"token mode with a timeout", map[string]string{"UTENA_TOKEN": strings.Repeat("a", 32), "UTENA_OIDC_TIMEOUT": "9s"}, "server.oidc_timeout"},
		{"token mode with a client ID", map[string]string{"UTENA_TOKEN": strings.Repeat("a", 32), "UTENA_OIDC_CLIENT_ID": "other"}, "server.oidc_client_id"},
		{"oidc with an empty client ID", map[string]string{"UTENA_AUTH": "oidc", "UTENA_OIDC_ISSUER": issuer, "UTENA_OIDC_AUDIENCE": "a", "UTENA_OIDC_CLIENT_ID": ""}, "server.oidc_client_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := serverEnv(t, nil, tt.vars)

			code, _, stderr := runWithEnv(t, env, "server")

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, tt.want)
			assert.NotContains(t, stderr, strings.Repeat("a", 32))
		})
	}
}

func TestServer_ATokenFileInOIDCModeExitsTwo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "token"), []byte(strings.Repeat("a", 32)+"\n"), 0o600))
	env := serverEnv(t, nil, map[string]string{"UTENA_CONFIG": cfg, "UTENA_AUTH": "oidc", "UTENA_OIDC_ISSUER": "https://idp.example.test", "UTENA_OIDC_AUDIENCE": "a"})

	code, _, stderr := runWithEnv(t, env, "server", "--oidc-timeout", "1s")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "a token must not be set")
}

func TestServer_AProviderThatFailsAtStartupExitsOne(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		arrange func(p *oidc.FakeProvider)
	}{
		{"discovery fails", func(p *oidc.FakeProvider) { p.SetFailDiscovery(true) }},
		{"another issuer", func(p *oidc.FakeProvider) { p.SetDiscoveryIssuer("https://other.example.test") }},
		{"an http jwks_uri", func(p *oidc.FakeProvider) { p.SetJWKSURI("http://keys.example.test/jwks") }},
		{"a key set that cannot be fetched", func(p *oidc.FakeProvider) { p.SetFailJWKS(true) }},
		{"a provider that hangs", func(p *oidc.FakeProvider) { p.SetHang(true) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := oidc.NewFakeProvider(t, "https://record.example.test/api")
			tt.arrange(p)
			env := serverEnv(t, p, map[string]string{"UTENA_AUTH": "oidc", "UTENA_OIDC_ISSUER": p.URL, "UTENA_OIDC_AUDIENCE": p.Audience, "UTENA_OIDC_TIMEOUT": "300ms"})

			code, _, stderr := runWithEnv(t, env, "server")

			assert.Equal(t, 1, code, stderr)
		})
	}
}

func TestServer_OIDCModeAcceptsAProviderTokenAndRefusesTheSharedTokenAndLogsTheSubject(t *testing.T) {
	p := oidc.NewFakeProvider(t, "https://record.example.test/api")
	db := testsupport.SettingFor(t, testsupport.NewDatabaseURL(t))
	// freeAddr releases its port: take it after the provider's TLS server holds its own,
	// or that server can be given the same port and answer the health checks.
	addr := freeAddr(t)
	env := envWith(t, map[string]string{
		db.Env:                   db.Value,
		"UTENA_LISTEN":           addr,
		"UTENA_AUTH":             "oidc",
		"UTENA_OIDC_ISSUER":      p.URL,
		"UTENA_OIDC_AUDIENCE":    p.Audience,
		"UTENA_SHUTDOWN_TIMEOUT": "1s",
	})
	env.provider = p.Client()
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

	assert.Equal(t, 401, get(t, "http://"+addr+"/hosts", ""))
	assert.Equal(t, 401, get(t, "http://"+addr+"/hosts", "Bearer "+testsupport.Token))
	assert.Equal(t, 200, get(t, "http://"+addr+"/hosts", "Bearer "+p.Token("user-1")))
	assert.Equal(t, 200, get(t, "http://"+addr+"/.well-known/oauth-protected-resource/api", ""))
	assert.Equal(t, 200, get(t, "http://"+addr+"/.well-known/oauth-protected-resource", ""))
	assert.Equal(t, 401, get(t, "http://"+addr+"/.well-known/oauth-protected-resource/other", ""))
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case r := <-done:
		assert.Equal(t, 0, r.code, r.stderr)
		assert.Contains(t, r.stderr, "sub=user-1")
	case <-time.After(testsupport.PatientTimeout):
		t.Fatal("server did not stop")
	}
}

func TestClient_AMalformedSessionFileExitsFourOnTheWorkspaceCommandsToo(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TOKEN": testsupportToken})
	c.writeRaw("{")

	code, _, stderr := runAppOn(context.Background(), c.env, newUtenaClient(c.env), &rex.FakeRunner{}, &workspace.FakeFiles{}, "workspace", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "run utena login")
	assert.Empty(t, c.srv.seen())
}
