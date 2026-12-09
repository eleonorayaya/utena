package oidc

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	FakeClientID = "test-client"
	FakeSubject  = "user-1"
	fakeKeyID    = "key-1"
)

var fakeKeys = sync.OnceValues(func() (*rsa.PrivateKey, *rsa.PrivateKey) {
	a, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	b, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return a, b
})

type FakeProvider struct {
	URL      string
	Audience string

	srv *httptest.Server
	t   testing.TB

	mu              sync.Mutex
	now             func() time.Time
	signing         *rsa.PrivateKey
	keyID           string
	extraKeys       []map[string]any
	codes           map[string]string
	refreshTokens   map[string]bool
	counter         int
	authorizations  []url.Values
	exchanges       []url.Values
	refreshes       []url.Values
	badRequests     int
	replays         int
	jwksFetches     int
	discoveries     int
	discoveryIssuer string
	jwksURI         string
	failJWKS        bool
	failDiscovery   bool
	hang            bool
	refuseProfile   bool
	omitRefresh     bool
	omitRefreshNext bool
	expiresIn       int
	userinfoName    string
	userinfoSub     string
	userinfoFail    bool
	userinfoCalls   int
	release         chan struct{}
}

func NewFakeProvider(t testing.TB, audience string) *FakeProvider {
	t.Helper()
	signing, _ := fakeKeys()
	p := &FakeProvider{
		Audience:      audience,
		t:             t,
		now:           time.Now,
		signing:       signing,
		keyID:         fakeKeyID,
		codes:         map[string]string{},
		refreshTokens: map[string]bool{},
		expiresIn:     3600,
		release:       make(chan struct{}),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("/authorize", p.authorize)
	mux.HandleFunc("/token", p.token)
	mux.HandleFunc("/jwks.json", p.jwks)
	mux.HandleFunc("/userinfo", p.userinfo)
	p.srv = httptest.NewTLSServer(mux)
	p.URL = p.srv.URL
	t.Cleanup(func() {
		close(p.release)
		p.srv.Close()
	})
	return p
}

func (p *FakeProvider) Client() *http.Client { return p.srv.Client() }

func (p *FakeProvider) Key() *rsa.PrivateKey { return p.signing }

func (p *FakeProvider) OtherKey() *rsa.PrivateKey {
	_, other := fakeKeys()
	return other
}

func (p *FakeProvider) SetClock(now func() time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now = now
}

func (p *FakeProvider) Set(f func(p *FakeProvider)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(p)
}

func (p *FakeProvider) SetFailJWKS(v bool) { p.Set(func(p *FakeProvider) { p.failJWKS = v }) }

func (p *FakeProvider) SetFailDiscovery(v bool) { p.Set(func(p *FakeProvider) { p.failDiscovery = v }) }

// SetRefuseProfile makes authorize answer a request for the profile scope with an invalid_scope redirect.
func (p *FakeProvider) SetRefuseProfile(v bool) { p.Set(func(p *FakeProvider) { p.refuseProfile = v }) }

func (p *FakeProvider) SetHang(v bool) { p.Set(func(p *FakeProvider) { p.hang = v }) }

func (p *FakeProvider) SetOmitRefresh(v bool) { p.Set(func(p *FakeProvider) { p.omitRefresh = v }) }

func (p *FakeProvider) SetOmitRefreshNext(v bool) {
	p.Set(func(p *FakeProvider) { p.omitRefreshNext = v })
}

func (p *FakeProvider) SetExpiresIn(seconds int) {
	p.Set(func(p *FakeProvider) { p.expiresIn = seconds })
}

func (p *FakeProvider) SetDiscoveryIssuer(v string) {
	p.Set(func(p *FakeProvider) { p.discoveryIssuer = v })
}

func (p *FakeProvider) SetJWKSURI(v string) { p.Set(func(p *FakeProvider) { p.jwksURI = v }) }

func (p *FakeProvider) AddJWK(k map[string]any) {
	p.Set(func(p *FakeProvider) { p.extraKeys = append(p.extraKeys, k) })
}

func (p *FakeProvider) ReplaceSigningKey(kid string) {
	p.Set(func(p *FakeProvider) { p.signing, p.keyID = p.OtherKey(), kid })
}

func (p *FakeProvider) JWKSFetches() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.jwksFetches
}

func (p *FakeProvider) Authorizations() []url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]url.Values(nil), p.authorizations...)
}

func (p *FakeProvider) Exchanges() []url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]url.Values(nil), p.exchanges...)
}

func (p *FakeProvider) Refreshes() []url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]url.Values(nil), p.refreshes...)
}

func (p *FakeProvider) Replays() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.replays
}

func (p *FakeProvider) BadRequests() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.badRequests
}

func (p *FakeProvider) Claims(sub, username string, lifetime time.Duration) map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.claimsLocked(sub, username, lifetime)
}

func (p *FakeProvider) claimsLocked(sub, username string, lifetime time.Duration) map[string]any {
	now := p.now()
	claims := map[string]any{
		"iss": p.URL,
		"sub": sub,
		"aud": []string{p.Audience},
		"iat": now.Unix(),
		"exp": now.Add(lifetime).Unix(),
	}
	if username != "" {
		claims["preferred_username"] = username
	}
	return claims
}

func (p *FakeProvider) KeyID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.keyID
}

func (p *FakeProvider) Token(sub string) string {
	return p.Sign(p.KeyID(), p.Claims(sub, "", time.Hour))
}

func (p *FakeProvider) Sign(kid string, claims map[string]any) string {
	return SignJWT(p.t, p.Key(), map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid}, claims)
}

func SignJWT(t testing.TB, key *rsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	h, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	c, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
	digest := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func PublicJWK(kid string, pub *rsa.PublicKey) map[string]any {
	return map[string]any{
		"kid": kid,
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

func (p *FakeProvider) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (p *FakeProvider) wait(r *http.Request) {
	p.mu.Lock()
	hang := p.hang
	p.mu.Unlock()
	if !hang {
		return
	}
	select {
	case <-r.Context().Done():
	case <-p.release:
	}
}

func (p *FakeProvider) discovery(w http.ResponseWriter, r *http.Request) {
	p.wait(r)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.discoveries++
	if p.failDiscovery {
		http.Error(w, "down", http.StatusInternalServerError)
		return
	}
	issuer := p.URL
	if p.discoveryIssuer != "" {
		issuer = p.discoveryIssuer
	}
	jwksURI := p.URL + "/jwks.json"
	if p.jwksURI != "" {
		jwksURI = p.jwksURI
	}
	p.writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                 issuer,
		"authorization_endpoint": p.URL + "/authorize",
		"token_endpoint":         p.URL + "/token",
		"jwks_uri":               jwksURI,
		"userinfo_endpoint":      p.URL + "/userinfo",
	})
}

// SetUserinfo sets the username the userinfo endpoint gives; fail makes it answer 500.
func (p *FakeProvider) SetUserinfo(name string, fail bool) {
	p.Set(func(p *FakeProvider) { p.userinfoName, p.userinfoFail = name, fail })
}

// SetUserinfoSub sets the sub the userinfo endpoint answers with; "" leaves it out.
func (p *FakeProvider) SetUserinfoSub(sub string) {
	p.Set(func(p *FakeProvider) { p.userinfoSub = sub })
}

// UserinfoCalls is how many times the userinfo endpoint was asked.
func (p *FakeProvider) UserinfoCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.userinfoCalls
}

func (p *FakeProvider) userinfo(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.userinfoCalls++
	if p.userinfoFail || r.Header.Get("Authorization") == "" {
		http.Error(w, "no", http.StatusInternalServerError)
		return
	}
	p.writeJSON(w, http.StatusOK, map[string]any{"sub": p.userinfoSub, "username": p.userinfoName})
}

func (p *FakeProvider) jwks(w http.ResponseWriter, r *http.Request) {
	p.wait(r)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.jwksFetches++
	if p.failJWKS {
		http.Error(w, "down", http.StatusInternalServerError)
		return
	}
	keys := []map[string]any{PublicJWK(p.keyID, &p.signing.PublicKey)}
	keys = append(keys, p.extraKeys...)
	p.writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (p *FakeProvider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.authorizations = append(p.authorizations, q)
	redirect, err := url.Parse(q.Get("redirect_uri"))
	ok := err == nil && redirect.Hostname() == "127.0.0.1" && redirect.Path == "/callback" &&
		q.Get("response_type") == "code" && q.Get("client_id") == FakeClientID &&
		q.Get("code_challenge") != "" && q.Get("code_challenge_method") == "S256" &&
		q.Get("state") != "" && q.Get("resource") == p.Audience &&
		strings.Contains(q.Get("scope"), "offline_access") && strings.Contains(q.Get("scope"), "openid")
	if !ok {
		p.badRequests++
		http.Error(w, "invalid authorization request", http.StatusBadRequest)
		return
	}
	if p.refuseProfile && slices.Contains(strings.Fields(q.Get("scope")), "profile") {
		target := *redirect
		rq := target.Query()
		rq.Set("error", "invalid_scope")
		rq.Set("state", q.Get("state"))
		target.RawQuery = rq.Encode()
		http.Redirect(w, r, target.String(), http.StatusFound)
		return
	}
	p.counter++
	code := fmt.Sprintf("code-%d", p.counter)
	p.codes[code] = q.Get("code_challenge")
	target := *redirect
	rq := target.Query()
	rq.Set("code", code)
	rq.Set("state", q.Get("state"))
	target.RawQuery = rq.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func (p *FakeProvider) oauthError(w http.ResponseWriter, code string) {
	p.badRequests++
	p.writeJSON(w, http.StatusBadRequest, map[string]string{"error": code})
}

func (p *FakeProvider) token(w http.ResponseWriter, r *http.Request) {
	p.wait(r)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	form := r.PostForm
	p.mu.Lock()
	defer p.mu.Unlock()
	switch form.Get("grant_type") {
	case "authorization_code":
		p.exchanges = append(p.exchanges, form)
		challenge, known := p.codes[form.Get("code")]
		sum := sha256.Sum256([]byte(form.Get("code_verifier")))
		if !known || challenge != base64.RawURLEncoding.EncodeToString(sum[:]) || form.Get("client_secret") != "" || form.Get("resource") != p.Audience || form.Get("client_id") != FakeClientID {
			p.oauthError(w, "invalid_grant")
			return
		}
		delete(p.codes, form.Get("code"))
		p.issue(w, !p.omitRefresh)
	case "refresh_token":
		p.refreshes = append(p.refreshes, form)
		if form.Get("resource") != p.Audience {
			p.oauthError(w, "invalid_target")
			return
		}
		old := form.Get("refresh_token")
		if !p.refreshTokens[old] {
			p.replays++
			p.refreshTokens = map[string]bool{}
			p.oauthError(w, "invalid_grant")
			return
		}
		delete(p.refreshTokens, old)
		p.issue(w, !p.omitRefreshNext)
	default:
		p.oauthError(w, "unsupported_grant_type")
	}
}

func (p *FakeProvider) issue(w http.ResponseWriter, withRefresh bool) {
	body := map[string]any{
		"access_token": p.signClaims(),
		"token_type":   "bearer",
		"expires_in":   p.expiresIn,
	}
	if withRefresh {
		p.counter++
		refresh := fmt.Sprintf("refresh-%d", p.counter)
		p.refreshTokens[refresh] = true
		body["refresh_token"] = refresh
	}
	p.writeJSON(w, http.StatusOK, body)
}

func (p *FakeProvider) signClaims() string {
	claims := p.claimsLocked(FakeSubject, "", time.Duration(p.expiresIn)*time.Second)
	return SignJWT(p.t, p.signing, map[string]any{"alg": "RS256", "typ": "JWT", "kid": p.keyID}, claims)
}

func (p *FakeProvider) IssueRefreshToken() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.counter++
	refresh := fmt.Sprintf("refresh-%d", p.counter)
	p.refreshTokens[refresh] = true
	return refresh
}
