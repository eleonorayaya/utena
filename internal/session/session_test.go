package session_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/oidc"
	"github.com/eleonorayaya/utena/internal/session"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const audience = "https://record.example.test/api"

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func listenFree(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

type loginWorld struct {
	t      *testing.T
	p      *oidc.FakeProvider
	dir    string
	store  *session.Store
	out    *syncBuffer
	params session.Params
}

func newLoginWorld(t *testing.T) *loginWorld {
	t.Helper()
	p := oidc.NewFakeProvider(t, audience)
	dir := filepath.Join(t.TempDir(), "config-dir")
	ln := listenFree(t)
	return &loginWorld{
		t: t, p: p, dir: dir, out: &syncBuffer{},
		store:  session.NewStore(filepath.Join(dir, "oidc.json"), ""),
		params: session.Params{Issuer: p.URL, Audience: audience, ClientID: oidc.FakeClientID, Port: ln.Addr().(*net.TCPAddr).Port, Listener: ln},
	}
}

func (w *loginWorld) login(console session.Console) (string, error) {
	console.Out = w.out
	if console.Wait == 0 {
		console.Wait = testsupport.PatientTimeout
	}
	return session.NewLogin(w.store, w.p.Client(), testsupport.PatientTimeout, console).Run(context.Background(), w.params)
}

func (w *loginWorld) follow(target string) error {
	w.t.Helper()
	resp, err := w.p.Client().Get(target)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (w *loginWorld) redirectOf(target string) string {
	w.t.Helper()
	client := *w.p.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Get(target)
	require.NoError(w.t, err)
	_ = resp.Body.Close()
	return resp.Header.Get("Location")
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	return info.Mode().Perm()
}

func TestLogin_TheBrowserReachingTheCallbackCompletesTheLogin(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)

	sub, err := w.login(session.Console{Open: w.follow})

	require.NoError(t, err)
	assert.Equal(t, oidc.FakeSubject, sub)
	auth := w.p.Authorizations()
	require.Len(t, auth, 1)
	assert.Equal(t, "S256", auth[0].Get("code_challenge_method"))
	assert.NotEmpty(t, auth[0].Get("code_challenge"))
	assert.Equal(t, audience, auth[0].Get("resource"))
	assert.NotEmpty(t, auth[0].Get("state"))
	assert.Equal(t, "openid profile offline_access", auth[0].Get("scope"))
	assert.Equal(t, fmt.Sprintf("http://127.0.0.1:%d/callback", w.params.Port), auth[0].Get("redirect_uri"))
	exchanges := w.p.Exchanges()
	require.Len(t, exchanges, 1)
	assert.NotEmpty(t, exchanges[0].Get("code_verifier"))
	assert.Empty(t, exchanges[0].Get("client_secret"))
	assert.Equal(t, audience, exchanges[0].Get("resource"))
	assert.Equal(t, auth[0].Get("redirect_uri"), exchanges[0].Get("redirect_uri"))
	assert.Contains(t, w.out.String(), "logged in as "+oidc.FakeSubject)

	sess, exists, err := w.store.Read()
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, audience, sess.Audience)
	assert.NotEmpty(t, sess.RefreshToken)
	assert.Equal(t, os.FileMode(0o600), mode(t, w.store.Path()))
	assert.Equal(t, os.FileMode(0o700), mode(t, w.dir))
	assert.Equal(t, os.FileMode(0o600), mode(t, w.store.Path()+".lock"))
}

func TestLogin_PastingTheFailedPageAddressWorksTheSameAndJunkIsRefused(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	reader, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })

	sub, err := w.login(session.Console{In: reader, Open: func(target string) error {
		go func() {
			_, _ = io.WriteString(writer, "not an address\n")
			_, _ = io.WriteString(writer, "http://127.0.0.1:1/callback?code=only\n")
			_, _ = io.WriteString(writer, w.redirectOf(target)+"\n")
		}()
		return nil
	}})

	require.NoError(t, err)
	assert.Equal(t, oidc.FakeSubject, sub)
	assert.Equal(t, 2, countOf(w.out.String(), "not the redirect address"))
	assert.Len(t, w.p.Exchanges(), 1)
}

func countOf(s, sub string) int {
	n := 0
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			n++
		}
	}
	return n
}

func TestLogin_AWrongStateExitsOneAndWritesNothing(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	reader, writer := io.Pipe()
	t.Cleanup(func() { _ = writer.Close() })

	_, err := w.login(session.Console{In: reader, Open: func(target string) error {
		go func() {
			u, _ := url.Parse(w.redirectOf(target))
			q := u.Query()
			q.Set("state", "forged")
			u.RawQuery = q.Encode()
			_, _ = io.WriteString(writer, u.String()+"\n")
		}()
		return nil
	}})

	var loginErr *session.Error
	require.ErrorAs(t, err, &loginErr)
	assert.Equal(t, 1, loginErr.Code)
	assert.Empty(t, w.p.Exchanges())
	_, exists, _ := w.store.Read()
	assert.False(t, exists)
}

func TestLogin_AnAnswerWithNoRefreshTokenExitsFourAndWritesNothing(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.p.SetOmitRefresh(true)

	_, err := w.login(session.Console{Open: w.follow})

	var loginErr *session.Error
	require.ErrorAs(t, err, &loginErr)
	assert.Equal(t, 4, loginErr.Code)
	assert.Contains(t, loginErr.Msg, "no refresh token")
	_, exists, _ := w.store.Read()
	assert.False(t, exists)
}

func TestLogin_AnInjectedListenerWinsOverAPortThatDisagreesWithIt(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	real := w.params.Port
	w.params.Port = 1

	_, err := w.login(session.Console{Open: w.follow})

	require.NoError(t, err)
	auth := w.p.Authorizations()
	require.Len(t, auth, 1)
	assert.Equal(t, fmt.Sprintf("http://127.0.0.1:%d/callback", real), auth[0].Get("redirect_uri"))
	assert.Contains(t, w.out.String(), fmt.Sprintf("-L %d:127.0.0.1:%d", real, real))
}

func TestLogin_ATakenPortExitsOneNamingItAndTheFlag(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.params.Listener = nil // the world's own listener still holds the port

	_, err := w.login(session.Console{Open: w.follow})

	var loginErr *session.Error
	require.ErrorAs(t, err, &loginErr)
	assert.Equal(t, 1, loginErr.Code)
	assert.Contains(t, loginErr.Msg, fmt.Sprint(w.params.Port))
	assert.Contains(t, loginErr.Msg, "--port")
}

func TestLogin_NothingWithinTheWaitExitsOne(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)

	_, err := w.login(session.Console{Wait: 150 * time.Millisecond})

	var loginErr *session.Error
	require.ErrorAs(t, err, &loginErr)
	assert.Equal(t, 1, loginErr.Code)
}

func TestLogin_ARefusalAtTheCallbackExitsOne(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)

	opens := 0
	_, err := w.login(session.Console{Open: func(string) error {
		opens++
		return w.follow(fmt.Sprintf("http://127.0.0.1:%d/callback?error=access_denied", w.params.Port))
	}})

	var loginErr *session.Error
	require.ErrorAs(t, err, &loginErr)
	assert.Equal(t, 1, loginErr.Code)
	assert.Contains(t, loginErr.Msg, "access_denied")
	assert.Equal(t, 1, opens, "only invalid_scope starts a second attempt")
}

func TestLogin_AProviderRefusingTheProfileScopeGetsASecondRequestWithoutItAndTheLoginSucceeds(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.p.SetRefuseProfile(true)

	sub, err := w.login(session.Console{Open: w.follow})

	require.NoError(t, err)
	assert.Equal(t, oidc.FakeSubject, sub)
	auth := w.p.Authorizations()
	require.Len(t, auth, 2)
	assert.Equal(t, "openid profile offline_access", auth[0].Get("scope"))
	assert.Equal(t, "openid offline_access", auth[1].Get("scope"))
	assert.NotEqual(t, auth[0].Get("state"), auth[1].Get("state"))
	assert.Contains(t, w.out.String(), "the provider refused the profile scope; logging in without it")
	_, exists, err := w.store.Read()
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestLogin_AProviderThatIsDownExitsFour(t *testing.T) {
	t.Parallel()
	w := newLoginWorld(t)
	w.p.SetFailDiscovery(true)

	_, err := w.login(session.Console{Open: w.follow})

	var loginErr *session.Error
	require.ErrorAs(t, err, &loginErr)
	assert.Equal(t, 4, loginErr.Code)
}

type refreshWorld struct {
	t       *testing.T
	p       *oidc.FakeProvider
	path    string
	timeout time.Duration
}

func newRefreshWorld(t *testing.T, expiresIn time.Duration) *refreshWorld {
	t.Helper()
	p := oidc.NewFakeProvider(t, audience)
	w := &refreshWorld{t: t, p: p, path: filepath.Join(t.TempDir(), "oidc.json"), timeout: testsupport.PatientTimeout}
	require.NoError(t, session.NewStore(w.path, "").Write(session.Session{
		Issuer: p.URL, Audience: audience, ClientID: oidc.FakeClientID,
		AccessToken: "old-access", AccessExpires: time.Now().Add(expiresIn), RefreshToken: p.IssueRefreshToken(),
	}))
	return w
}

func (w *refreshWorld) refresher() (*session.Refresher, *session.Store) {
	store := session.NewStore(w.path, "")
	return session.NewRefresher(store, w.p.Client(), time.Now, w.timeout), store
}

func TestRefresher_AFreshTokenIsUsedWithoutCallingTheProvider(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, time.Hour)
	w.p.SetFailDiscovery(true)
	r, _ := w.refresher()

	token, err := r.AccessToken(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "old-access", token)
	assert.Empty(t, w.p.Refreshes())
}

func TestRefresher_AnExpiredTokenRefreshesOnceWithTheResourceAndStoresTheNewRefreshToken(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, 30*time.Second)
	r, store := w.refresher()
	before, _, err := store.Read()
	require.NoError(t, err)

	token, err := r.AccessToken(context.Background())

	require.NoError(t, err)
	assert.NotEqual(t, "old-access", token)
	refreshes := w.p.Refreshes()
	require.Len(t, refreshes, 1)
	assert.Equal(t, audience, refreshes[0].Get("resource"))
	assert.Equal(t, before.RefreshToken, refreshes[0].Get("refresh_token"))
	after, _, err := store.Read()
	require.NoError(t, err)
	assert.Equal(t, token, after.AccessToken)
	assert.NotEqual(t, before.RefreshToken, after.RefreshToken)
	assert.Equal(t, 0, w.p.BadRequests())
}

func TestRefresher_AResponseWithoutARefreshTokenKeepsTheOldOne(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, 0)
	w.p.SetOmitRefreshNext(true)
	r, store := w.refresher()
	before, _, err := store.Read()
	require.NoError(t, err)

	token, err := r.AccessToken(context.Background())

	require.NoError(t, err)
	after, _, err := store.Read()
	require.NoError(t, err)
	assert.Equal(t, token, after.AccessToken)
	assert.Equal(t, before.RefreshToken, after.RefreshToken)
}

func TestRefresher_TwoProcessesWithAnExpiredTokenCauseOneRefreshAndNoReplay(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, 0)
	tokens := make(chan string, 8)
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, _ := w.refresher()
			token, err := r.AccessToken(context.Background())
			assert.NoError(t, err)
			tokens <- token
		}()
	}
	wg.Wait()
	close(tokens)

	assert.Len(t, w.p.Refreshes(), 1)
	assert.Zero(t, w.p.Replays())
	seen := map[string]bool{}
	for token := range tokens {
		seen[token] = true
	}
	assert.Len(t, seen, 1)
}

func TestRefresher_AFailureReleasesTheLock(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, 0)
	w.p.SetFailDiscovery(true)
	r, store := w.refresher()

	_, err := r.AccessToken(context.Background())
	require.Error(t, err)

	unlock, err := store.Lock(200 * time.Millisecond)
	require.NoError(t, err)
	unlock()
}

func TestRefresher_AProviderThatHangsEndsTheCallAtTheTimeoutAndReleasesTheLock(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, 0)
	w.timeout = 300 * time.Millisecond
	w.p.SetHang(true)
	r, store := w.refresher()

	start := time.Now()
	_, err := r.AccessToken(context.Background())

	require.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
	unlock, err := store.Lock(200 * time.Millisecond)
	require.NoError(t, err)
	unlock()
}

func TestRefresher_ALockHeldByAnotherProcessEndsTheCallAtTheTimeout(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, 0)
	w.timeout = 200 * time.Millisecond
	holder := session.NewStore(w.path, "")
	unlock, err := holder.Lock(time.Second)
	require.NoError(t, err)
	t.Cleanup(unlock)
	r, _ := w.refresher()

	_, err = r.AccessToken(context.Background())

	assert.True(t, errors.Is(err, session.ErrLocked), "%v", err)
	assert.Empty(t, w.p.Refreshes())
}

func TestRefresher_InvalidGrantIsAnExpiredSession(t *testing.T) {
	t.Parallel()
	w := newRefreshWorld(t, 0)
	require.NoError(t, session.NewStore(w.path, "").Write(session.Session{
		Issuer: w.p.URL, Audience: audience, ClientID: oidc.FakeClientID,
		AccessToken: "old", AccessExpires: time.Now().Add(-time.Minute), RefreshToken: "spent",
	}))
	r, _ := w.refresher()

	_, err := r.AccessToken(context.Background())

	assert.ErrorIs(t, err, session.ErrExpired)
}

func TestStore_ABadFileIsAFileErrorNamingTheFileAndLogin(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"not json":      "{",
		"a missing key": `{"issuer":"https://idp.example.test","audience":"a","client_id":"c","access_token":"x","access_expires":"2030-01-01T00:00:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "oidc.json")
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

			_, exists, err := session.NewStore(path, "").Read()

			var fe *session.FileError
			require.ErrorAs(t, err, &fe)
			assert.True(t, exists)
			assert.Contains(t, err.Error(), path)
			assert.Contains(t, err.Error(), "run utena login")
		})
	}
}

func TestStore_RemoveIsFineForAMissingFile(t *testing.T) {
	t.Parallel()
	assert.NoError(t, session.NewStore(filepath.Join(t.TempDir(), "oidc.json"), "").Remove())
}

func TestStore_TheLockIsNextToTheSessionFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "utena", "oidc.json")
	store := session.NewStore(path, "")

	unlock, err := store.Lock(time.Second)
	require.NoError(t, err)
	t.Cleanup(unlock)

	assert.Equal(t, filepath.Dir(path), filepath.Dir(store.LockPath()))
	assert.FileExists(t, store.LockPath())
	_, err = session.NewStore(path, "").Lock(100 * time.Millisecond)
	assert.ErrorIs(t, err, session.ErrLocked)
}

func legacySession() session.Session {
	return session.Session{
		Issuer: "https://idp.example.test", Audience: audience, ClientID: "c",
		AccessToken: "legacy-access", AccessExpires: time.Now().Add(time.Hour), RefreshToken: "legacy-refresh",
	}
}

func TestStore_ASessionOnlyInTheOldPlaceIsReadAndMoved(t *testing.T) {
	t.Parallel()
	legacy := filepath.Join(t.TempDir(), "oidc.json")
	path := filepath.Join(t.TempDir(), "utena", "oidc.json")
	require.NoError(t, session.NewStore(legacy, "").Write(legacySession()))

	sess, exists, err := session.NewStore(path, legacy).Read()

	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, "legacy-access", sess.AccessToken)
	assert.FileExists(t, path)
	assert.NoFileExists(t, legacy)
}

func TestStore_ASessionInAReadOnlyOldDirIsUsedAndTheNewCopyWinsAfterAWrite(t *testing.T) {
	legacyDir := t.TempDir()
	legacy := filepath.Join(legacyDir, "oidc.json")
	path := filepath.Join(t.TempDir(), "utena", "oidc.json")
	require.NoError(t, session.NewStore(legacy, "").Write(legacySession()))
	readOnlyDir(t, legacyDir)
	store := session.NewStore(path, legacy)

	sess, exists, err := store.Read()
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, "legacy-access", sess.AccessToken)
	assert.FileExists(t, path)
	assert.FileExists(t, legacy)

	sess.AccessToken = "new-access"
	require.NoError(t, store.Write(sess))
	got, _, err := store.Read()
	require.NoError(t, err)
	assert.Equal(t, "new-access", got.AccessToken)
}

func TestStore_RemoveDeletesTheOldCopyToo(t *testing.T) {
	t.Parallel()
	legacy := filepath.Join(t.TempDir(), "oidc.json")
	path := filepath.Join(t.TempDir(), "utena", "oidc.json")
	require.NoError(t, session.NewStore(legacy, "").Write(legacySession()))
	require.NoError(t, session.NewStore(path, "").Write(legacySession()))
	require.NoError(t, os.WriteFile(legacy, []byte("{}"), 0o600))

	require.NoError(t, session.NewStore(path, legacy).Remove())

	assert.NoFileExists(t, path)
	assert.NoFileExists(t, legacy)
}

func readOnlyDir(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Chmod(path, 0o500))
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
	if f, err := os.CreateTemp(path, "probe"); err == nil {
		_ = f.Close()
		t.Skip("the directory stays writable (running as root?)")
	}
}

func TestRefresher_AFreshTokenInAReadOnlySessionDirNeedsNoLockAndNoWrite(t *testing.T) {
	w := newRefreshWorld(t, time.Hour)
	readOnlyDir(t, filepath.Dir(w.path))
	store := session.NewStore(w.path, "")
	r := session.NewRefresher(store, w.p.Client(), time.Now, w.timeout)

	token, err := r.AccessToken(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "old-access", token)
	assert.NoFileExists(t, store.LockPath())
}

func TestRefresher_AnExpiredTokenInAReadOnlySessionDirFailsBeforeUsingTheRefreshToken(t *testing.T) {
	w := newRefreshWorld(t, 0)
	store := session.NewStore(w.path, "")
	unlock, err := store.Lock(time.Second)
	require.NoError(t, err)
	unlock()
	readOnlyDir(t, filepath.Dir(w.path))
	r := session.NewRefresher(store, w.p.Client(), time.Now, w.timeout)

	_, err = r.AccessToken(context.Background())

	require.Error(t, err)
	assert.ErrorIs(t, err, session.ErrReadOnly)
	assert.Contains(t, err.Error(), "outside the sandbox")
	assert.Empty(t, w.p.Refreshes())
	unlock, lockErr := store.Lock(200 * time.Millisecond)
	require.NoError(t, lockErr)
	unlock()
}

func TestRefresher_AnExpiredSessionInAReadOnlyOldConfigDirRefreshesIntoTheNewPlace(t *testing.T) {
	p := oidc.NewFakeProvider(t, audience)
	legacyDir := t.TempDir()
	legacy := filepath.Join(legacyDir, "oidc.json")
	path := filepath.Join(t.TempDir(), "utena", "oidc.json")
	require.NoError(t, session.NewStore(legacy, "").Write(session.Session{
		Issuer: p.URL, Audience: audience, ClientID: oidc.FakeClientID,
		AccessToken: "old-access", AccessExpires: time.Now().Add(-time.Minute), RefreshToken: p.IssueRefreshToken(),
	}))
	readOnlyDir(t, legacyDir)
	store := session.NewStore(path, legacy)
	r := session.NewRefresher(store, p.Client(), time.Now, testsupport.PatientTimeout)

	token, err := r.AccessToken(context.Background())

	require.NoError(t, err)
	assert.NotEqual(t, "old-access", token)
	assert.Len(t, p.Refreshes(), 1)
	assert.Equal(t, filepath.Dir(path), filepath.Dir(store.LockPath()))
	got, _, err := session.NewStore(path, "").Read()
	require.NoError(t, err)
	assert.Equal(t, token, got.AccessToken)
}
