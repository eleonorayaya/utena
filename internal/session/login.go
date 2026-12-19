package session

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/oidc"
)

type Console struct {
	In   io.Reader
	Out  io.Writer
	Open func(string) error
	Wait time.Duration
	Now  func() time.Time
}

type Params struct {
	Issuer   string
	Audience string
	ClientID string
	Port     int
	// Listener, when set, takes the redirect callback instead of a new listener on Port. Run then uses the listener's port, whatever Port holds.
	Listener net.Listener
}

type Error struct {
	Code int
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func fail(code int, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

type Login struct {
	store    *Store
	provider *http.Client
	timeout  time.Duration
	console  Console
}

func NewLogin(store *Store, provider *http.Client, timeout time.Duration, console Console) *Login {
	return &Login{store: store, provider: provider, timeout: timeout, console: console}
}

type callback struct {
	code   string
	state  string
	denied string
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (l *Login) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(l.console.Out, format, args...)
}

func (l *Login) Run(ctx context.Context, p Params) (string, error) {
	discoverCtx, cancel := context.WithTimeout(ctx, l.timeout)
	meta, err := oidc.Discover(discoverCtx, l.provider, p.Issuer)
	cancel()
	if err != nil {
		return "", fail(exitcode.Other, "%v", err)
	}
	if !oidc.IsHTTPS(meta.AuthorizationEndpoint) || !oidc.IsHTTPS(meta.TokenEndpoint) {
		return "", fail(exitcode.Other, "discover %s: the authorization and token endpoints must be https URLs", p.Issuer)
	}
	unlock, err := l.store.Lock(l.timeout)
	if err != nil {
		return "", fail(exitcode.Other, "%v", err)
	}
	defer unlock()
	ln := p.Listener
	if ln == nil {
		ln, err = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p.Port)))
		if err != nil {
			return "", fail(exitcode.Failure, "port %d is not free for the login redirect; choose another with --port: %v", p.Port, err)
		}
	}
	p.Port = ln.Addr().(*net.TCPAddr).Port
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", p.Port)
	results := make(chan callback, 2)
	srv := &http.Server{Handler: callbackHandler(results), ReadHeaderTimeout: l.timeout}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()
	if l.console.In != nil {
		go l.readPasted(results)
	}

	const withProfile, withoutProfile = "openid profile offline_access", "openid offline_access"
	at, err := l.attempt(ctx, meta, p, redirect, withProfile, results)
	if err != nil {
		return "", err
	}
	if at.got.denied == "invalid_scope" {
		l.printf("the provider refused the profile scope; logging in without it, so the server may show your uuid instead of your username\n")
		if at, err = l.attempt(ctx, meta, p, redirect, withoutProfile, results); err != nil {
			return "", err
		}
	}
	if at.got.denied != "" {
		return "", fail(exitcode.Failure, "the provider refused the login: %s", at.got.denied)
	}
	if at.got.state != at.state {
		return "", fail(exitcode.Failure, "the state in the redirect does not match this login")
	}
	return l.complete(ctx, meta, p, redirect, at.verifier, at.got.code)
}

type attempted struct {
	state, verifier string
	got             callback
}

func (l *Login) attempt(ctx context.Context, meta oidc.Metadata, p Params, redirect, scope string, results <-chan callback) (attempted, error) {
	state, err := randomString(16)
	if err != nil {
		return attempted{}, fail(exitcode.Failure, "%v", err)
	}
	verifier, err := randomString(32)
	if err != nil {
		return attempted{}, fail(exitcode.Failure, "%v", err)
	}
	challenge := sha256.Sum256([]byte(verifier))
	authURL, err := url.Parse(meta.AuthorizationEndpoint)
	if err != nil {
		return attempted{}, fail(exitcode.Other, "authorization_endpoint: %v", err)
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", redirect)
	q.Set("scope", scope)
	q.Set("resource", p.Audience)
	q.Set("state", state)
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	q.Set("code_challenge_method", "S256")
	authURL.RawQuery = q.Encode()

	l.printf("Open this address in a browser to log in:\n%s\n", authURL.String())
	l.printf("If the browser is on another machine, it will end on a page that fails to load; paste that page's address here and press Enter (or forward the port: ssh -L %d:127.0.0.1:%d HOST).\n", p.Port, p.Port)
	if l.console.Open != nil {
		_ = l.console.Open(authURL.String())
	}

	timer := time.NewTimer(l.console.Wait)
	defer timer.Stop()
	select {
	case got := <-results:
		return attempted{state: state, verifier: verifier, got: got}, nil
	case <-timer.C:
		return attempted{}, fail(exitcode.Failure, "no login completed within %s", l.console.Wait)
	case <-ctx.Done():
		return attempted{}, fail(exitcode.Failure, "login cancelled")
	}
}

func (l *Login) complete(ctx context.Context, meta oidc.Metadata, p Params, redirect, verifier, code string) (string, error) {
	tr, err := postToken(ctx, l.provider, meta.TokenEndpoint, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirect},
		"client_id":     {p.ClientID},
		"code_verifier": {verifier},
		"resource":      {p.Audience},
	}, l.timeout)
	if err != nil {
		return "", fail(exitcode.Other, "%v", err)
	}
	if tr.AccessToken == "" {
		return "", fail(exitcode.Other, "the provider returned no access token")
	}
	if tr.RefreshToken == "" {
		return "", fail(exitcode.Other, "provider returned no refresh token; the client needs the offline_access scope")
	}
	now := time.Now
	if l.console.Now != nil {
		now = l.console.Now
	}
	err = l.store.Write(Session{
		Issuer:        p.Issuer,
		Audience:      p.Audience,
		ClientID:      p.ClientID,
		AccessToken:   tr.AccessToken,
		AccessExpires: now().Add(time.Duration(tr.ExpiresIn) * time.Second),
		RefreshToken:  tr.RefreshToken,
	})
	if err != nil {
		return "", fail(exitcode.Failure, "write the session file: %v", err)
	}
	sub := subject(tr.AccessToken)
	if sub != "" {
		l.printf("logged in as %s\n", sub)
	} else {
		l.printf("logged in\n")
	}
	return sub, nil
}

func callbackHandler(results chan<- callback) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if e := q.Get("error"); e != "" {
			send(results, callback{denied: e})
			_, _ = io.WriteString(w, "login refused: you can close this tab\n")
			return
		}
		if q.Get("code") == "" || q.Get("state") == "" {
			http.Error(w, "missing code or state", http.StatusBadRequest)
			return
		}
		send(results, callback{code: q.Get("code"), state: q.Get("state")})
		_, _ = io.WriteString(w, "logged in: you can close this tab\n")
	})
	return mux
}

func send(results chan<- callback, c callback) {
	select {
	case results <- c:
	default:
	}
}

func (l *Login) readPasted(results chan<- callback) {
	sc := bufio.NewScanner(l.console.In)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Query().Get("code") == "" || u.Query().Get("state") == "" {
			l.printf("that is not the redirect address: it needs a code and a state; paste the address the browser ended on\n")
			continue
		}
		send(results, callback{code: u.Query().Get("code"), state: u.Query().Get("state")})
		return
	}
}

func subject(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var c struct {
		Sub string `json:"sub"`
	}
	if json.Unmarshal(data, &c) != nil {
		return ""
	}
	return c.Sub
}
