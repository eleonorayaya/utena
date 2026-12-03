package main

import (
	"context"
	"fmt"
	"io"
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

	"github.com/eleonorayaya/utena/internal/oidc"
	"github.com/eleonorayaya/utena/internal/rex"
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
	return &oidcCase{t: t, p: p, srv: srv, env: env, dir: dir, path: filepath.Join(dir, "oidc.json")}
}

func (c *oidcCase) writeSession(access string, expires time.Duration, refresh string) {
	c.t.Helper()
	require.NoError(c.t, session.NewStore(c.path).Write(session.Session{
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

func TestClient_APlainHTTPServerToARemoteHostIsStillRefusedWithASession(t *testing.T) {
	t.Parallel()
	env, dir := clientEnv(t, "http://record.example.test:7400", map[string]string{"UTENA_TOKEN": testsupportToken})
	require.NoError(t, session.NewStore(filepath.Join(dir, "oidc.json")).Write(session.Session{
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
			require.NoError(t, os.WriteFile(c.path, []byte(content), 0o600))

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
	unlock, err := session.NewStore(c.path).Lock(200 * time.Millisecond)
	require.NoError(t, err)
	unlock()
}

func TestClient_ALockHeldByAnotherProcessEndsTheCallAtTheClientTimeoutWithExitFour(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TIMEOUT": "300ms"})
	c.writeSession("session-access", -time.Minute, c.p.IssueRefreshToken())
	unlock, err := session.NewStore(c.path).Lock(time.Second)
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
				require.NoError(t, os.WriteFile(c.path, []byte(content), 0o600))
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
	unlock, err := session.NewStore(c.path).Lock(time.Second)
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

func TestLogin_LogsInAndWritesTheSessionWithTheDefaultsFromTheEnvironment(t *testing.T) {
	t.Parallel()
	audience := "https://record.example.test/api"
	p := oidc.NewFakeProvider(t, audience)
	env, dir := clientEnv(t, "", map[string]string{"UTENA_OIDC_ISSUER": p.URL, "UTENA_OIDC_AUDIENCE": audience})
	env.provider = p.Client()
	env.openURL = followURL(t, p)
	port := freeLoopbackPort(t)

	code, stdout, stderr := runWithEnv(t, env, "login", "--client-id", oidc.FakeClientID, "--port", fmt.Sprint(port))

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "logged in as "+oidc.FakeSubject)
	sess, exists, err := session.NewStore(filepath.Join(dir, "oidc.json")).Read()
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, p.URL, sess.Issuer)
	assert.Equal(t, audience, sess.Audience)
	assert.Equal(t, fmt.Sprintf("http://127.0.0.1:%d/callback", port), p.Authorizations()[0].Get("redirect_uri"))
}

func TestLogin_PastingTheAddressOnStandardInputLogsIn(t *testing.T) {
	t.Parallel()
	audience := "https://record.example.test/api"
	p := oidc.NewFakeProvider(t, audience)
	env, _ := clientEnv(t, "", nil)
	reader, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })
	env.stdin = reader
	env.provider = p.Client()
	noRedirect := *p.Client()
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	env.openURL = func(target string) error {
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

	code, _, stderr := runWithEnv(t, env, "login", "--issuer", p.URL, "--audience", audience, "--client-id", oidc.FakeClientID, "--port", fmt.Sprint(freeLoopbackPort(t)))

	assert.Equal(t, 0, code, stderr)
}

func TestLogin_BadCommandLinesExitTwoAndNothingIsContacted(t *testing.T) {
	t.Parallel()
	p := oidc.NewFakeProvider(t, "https://record.example.test/api")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no issuer", []string{"login", "--audience", "https://r.example.test"}, "--issuer"},
		{"no audience", []string{"login", "--issuer", p.URL}, "--audience"},
		{"an http issuer", []string{"login", "--issuer", "http://idp.example.test", "--audience", "https://r.example.test"}, "https"},
		{"an issuer with a trailing slash", []string{"login", "--issuer", p.URL + "/", "--audience", "https://r.example.test"}, "trailing slash"},
		{"an audience that is not a URL", []string{"login", "--issuer", p.URL, "--audience", "record"}, "--audience"},
		{"a bad port", []string{"login", "--issuer", p.URL, "--audience", "https://r.example.test", "--port", "70000"}, "--port"},
		{"an argument", []string{"login", "extra"}, "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, dir := clientEnv(t, "", nil)
			env.provider = p.Client()

			code, _, stderr := runWithEnv(t, env, tt.args...)

			assert.Equal(t, 2, code, stderr)
			assert.Contains(t, stderr, tt.want)
			assert.NoFileExists(t, filepath.Join(dir, "oidc.json"))
		})
	}
	assert.Empty(t, p.Authorizations())
}

func TestLogin_AProviderThatIsDownExitsFour(t *testing.T) {
	t.Parallel()
	p := oidc.NewFakeProvider(t, "https://record.example.test/api")
	p.SetFailDiscovery(true)
	env, _ := clientEnv(t, "", nil)
	env.provider = p.Client()

	code, _, stderr := runWithEnv(t, env, "login", "--issuer", p.URL, "--audience", "https://record.example.test/api", "--port", fmt.Sprint(freeLoopbackPort(t)))

	assert.Equal(t, 4, code, stderr)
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
	addr := freeAddr(t)
	p := oidc.NewFakeProvider(t, "https://record.example.test/api")
	db := testsupport.SettingFor(t, testsupport.NewDatabaseURL(t))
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
	require.Eventually(t, func() bool { return get(t, "http://"+addr+"/healthz", "") == 200 }, 10*time.Second, 20*time.Millisecond)

	assert.Equal(t, 401, get(t, "http://"+addr+"/hosts", ""))
	assert.Equal(t, 401, get(t, "http://"+addr+"/hosts", "Bearer "+testsupport.Token))
	assert.Equal(t, 200, get(t, "http://"+addr+"/hosts", "Bearer "+p.Token("user-1")))
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case r := <-done:
		assert.Equal(t, 0, r.code, r.stderr)
		assert.Contains(t, r.stderr, "sub=user-1")
	case <-time.After(10 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestClient_AMalformedSessionFileExitsFourOnTheWorkspaceCommandsToo(t *testing.T) {
	t.Parallel()
	c := newOIDCCase(t, 200, map[string]string{"UTENA_TOKEN": testsupportToken})
	require.NoError(t, os.WriteFile(c.path, []byte("{"), 0o600))

	code, _, stderr := runAppOn(context.Background(), c.env, newUtenaClient(c.env), &rex.FakeRunner{}, &workspace.FakeFiles{}, "workspace", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "run utena login")
	assert.Empty(t, c.srv.seen())
}
