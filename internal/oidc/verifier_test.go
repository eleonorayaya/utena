package oidc_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/oidc"
)

const audience = "https://record.example.test/api"

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *clock { return &clock{now: time.Now()} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type world struct {
	p      *oidc.FakeProvider
	v      *oidc.Verifier
	clock  *clock
	logs   *bytes.Buffer
	logger *slog.Logger
}

func newWorld(t *testing.T) *world {
	t.Helper()
	p := oidc.NewFakeProvider(t, audience)
	c := newClock()
	p.SetClock(c.Now)
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(&syncWriter{w: logs}, nil))
	v, err := oidc.NewVerifier(context.Background(), oidc.Settings{Issuer: p.URL, Audience: audience, Timeout: 2 * time.Second}, p.Client(), c.Now, logger)
	require.NoError(t, err)
	return &world{p: p, v: v, clock: c, logs: logs, logger: logger}
}

type syncWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (s *syncWriter) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(b)
}

func (w *world) check(token string) (string, string) {
	sub, _, reason := w.v.Authenticate(context.Background(), "Bearer "+token)
	return sub, reason
}

func claimsWith(w *world, change func(c map[string]any)) map[string]any {
	c := w.p.Claims("user-1", "", time.Hour)
	change(c)
	return c
}

func without(key string) func(map[string]any) { return func(c map[string]any) { delete(c, key) } }

func set(key string, value any) func(map[string]any) {
	return func(c map[string]any) { c[key] = value }
}

func segment(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(data)
}

func TestVerifier_AValidTokenIsAcceptedWithItsSubject(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	sub, reason := w.check(w.p.Token("user-1"))

	assert.Equal(t, "user-1", sub)
	assert.Empty(t, reason)
}

func TestVerifier_APreferredUsernameIsReturnedRawAndAnAbsentOneIsEmpty(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	tests := map[string]string{"a name": "ann", "a name the server would refuse": "a b", "no claim": ""}
	for name, username := range tests {
		t.Run(name, func(t *testing.T) {
			token := w.p.Sign(w.p.KeyID(), w.p.Claims("user-1", username, time.Hour))

			sub, got, reason := w.v.Authenticate(context.Background(), "Bearer "+token)

			assert.Equal(t, "user-1", sub)
			assert.Equal(t, username, got)
			assert.Empty(t, reason)
		})
	}
}

func TestVerifier_AnAudienceThatIsAStringIsAccepted(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	sub, reason := w.check(w.p.Sign(w.p.KeyID(), claimsWith(w, set("aud", audience))))

	assert.Equal(t, "user-1", sub)
	assert.Empty(t, reason)
}

func TestVerifier_ARefusedTokenGetsItsOwnReason(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	good := w.p.Token("user-1")
	parts := strings.Split(good, ".")
	hmacToken := func() string {
		head := segment(t, map[string]any{"alg": "HS256", "kid": w.p.KeyID()})
		body := parts[1]
		mac := hmac.New(sha256.New, []byte("public key as secret"))
		mac.Write([]byte(head + "." + body))
		return head + "." + body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	}
	noneToken := segment(t, map[string]any{"alg": "none", "kid": w.p.KeyID()}) + "." + parts[1] + "."
	w.p.AddJWK(map[string]any{"kid": "ec-key", "kty": "EC", "crv": "P-256", "x": "AA", "y": "AA"})
	require.NoError(t, nil)
	otherSigned := oidc.SignJWT(t, w.p.OtherKey(), map[string]any{"alg": "RS256", "kid": w.p.KeyID()}, w.p.Claims("user-1", "", time.Hour))
	signAs := func(change func(map[string]any)) string { return w.p.Sign(w.p.KeyID(), claimsWith(w, change)) }
	tests := []struct {
		name   string
		header string
		token  string
		reason string
	}{
		{"no header", "", "", oidc.ReasonMissing},
		{"not a bearer", "Basic abc", "", oidc.ReasonMalformed},
		{"two segments", "", parts[0] + "." + parts[1], oidc.ReasonMalformed},
		{"four segments", "", good + ".x", oidc.ReasonMalformed},
		{"not base64", "", "!!.!!.!!", oidc.ReasonMalformed},
		{"alg none", "", noneToken, oidc.ReasonMalformed},
		{"alg HS256", "", hmacToken(), oidc.ReasonMalformed},
		{"missing kid", "", oidc.SignJWT(t, w.p.Key(), map[string]any{"alg": "RS256"}, w.p.Claims("user-1", "", time.Hour)), oidc.ReasonMalformed},
		{"unknown kid", "", w.p.Sign("nobody", w.p.Claims("user-1", "", time.Hour)), oidc.ReasonSignature},
		{"key that is not RSA", "", w.p.Sign("ec-key", w.p.Claims("user-1", "", time.Hour)), oidc.ReasonSignature},
		{"signature from another key", "", otherSigned, oidc.ReasonSignature},
		{"wrong issuer", "", signAs(set("iss", "https://other.example.test")), oidc.ReasonIssuer},
		{"audience missing", "", signAs(without("aud")), oidc.ReasonAudience},
		{"another audience", "", signAs(set("aud", []string{"https://elsewhere.example.test/api"})), oidc.ReasonAudience},
		{"sub-path of the audience", "", signAs(set("aud", []string{audience + "/sub"})), oidc.ReasonAudience},
		{"exp missing", "", signAs(without("exp")), oidc.ReasonMalformed},
		{"expired", "", signAs(set("exp", time.Now().Add(-time.Hour).Unix())), oidc.ReasonExpired},
		{"nbf in the future", "", signAs(set("nbf", time.Now().Add(time.Hour).Unix())), oidc.ReasonExpired},
		{"sub missing", "", signAs(without("sub")), oidc.ReasonMalformed},
		{"sub empty", "", signAs(set("sub", "")), oidc.ReasonMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := tt.header
			if tt.token != "" {
				header = "Bearer " + tt.token
			}
			sub, username, reason := w.v.Authenticate(context.Background(), header)
			assert.Empty(t, sub)
			assert.Empty(t, username)
			assert.Equal(t, tt.reason, reason)
		})
	}
}

func TestVerifier_ATokenAFewSecondsPastExpiryIsWithinTheLeeway(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	sub, reason := w.check(w.p.Sign(w.p.KeyID(), claimsWith(w, set("exp", time.Now().Add(-10*time.Second).Unix()))))

	assert.Equal(t, "user-1", sub)
	assert.Empty(t, reason)
}

func TestVerifier_AnUnknownKidCausesOneRefetchAndThenSucceeds(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	require.Equal(t, 1, w.p.JWKSFetches())
	w.p.ReplaceSigningKey("rotated")

	sub, reason := w.check(w.p.Token("user-1"))

	assert.Equal(t, "user-1", sub)
	assert.Empty(t, reason)
	assert.Equal(t, 2, w.p.JWKSFetches())
}

func TestVerifier_AFloodOfUnknownKidsRefetchesAtMostOnceAMinute(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, reason := w.check(w.p.Sign("unknown-"+string(rune('a'+i%20)), w.p.Claims("user-1", "", time.Hour)))
			assert.Equal(t, oidc.ReasonSignature, reason)
		}()
	}
	wg.Wait()
	assert.Equal(t, 2, w.p.JWKSFetches())

	_, reason := w.check(w.p.Sign("another", w.p.Claims("user-1", "", time.Hour)))
	assert.Equal(t, oidc.ReasonSignature, reason)
	assert.Equal(t, 2, w.p.JWKSFetches())

	w.clock.Advance(61 * time.Second)
	_, reason = w.check(w.p.Sign("another", w.p.Claims("user-1", "", time.Hour)))
	assert.Equal(t, oidc.ReasonSignature, reason)
	assert.Equal(t, 3, w.p.JWKSFetches())
}

func TestVerifier_AKeySetOlderThanFifteenMinutesIsRefetchedOnTheNextCheck(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.clock.Advance(16 * time.Minute)

	sub, reason := w.check(w.p.Sign(w.p.KeyID(), w.p.Claims("user-1", "", time.Hour)))

	assert.Equal(t, "user-1", sub)
	assert.Empty(t, reason)
	assert.Equal(t, 2, w.p.JWKSFetches())
}

func TestVerifier_AFailingRefetchKeepsTheOldKeysServingAndLogsAWarning(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.p.SetFailJWKS(true)
	w.clock.Advance(16 * time.Minute)

	sub, reason := w.check(w.p.Sign(w.p.KeyID(), w.p.Claims("user-1", "", time.Hour)))

	assert.Equal(t, "user-1", sub)
	assert.Empty(t, reason)
	assert.Equal(t, 2, w.p.JWKSFetches())
	assert.Contains(t, w.logs.String(), "level=WARN")
	assert.Contains(t, w.logs.String(), "key set refetch failed")
}

func TestNewVerifier_StartupFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		arrange func(p *oidc.FakeProvider)
		timeout time.Duration
		want    string
	}{
		// Only the hang case depends on the timeout; the others get one far longer than
		// any CPU contention, so they never hit it.
		{"discovery fails", func(p *oidc.FakeProvider) { p.SetFailDiscovery(true) }, time.Minute, "answered 500"},
		{"issuer differs", func(p *oidc.FakeProvider) { p.SetDiscoveryIssuer("https://other.example.test") }, time.Minute, "names itself"},
		{"jwks_uri is http", func(p *oidc.FakeProvider) { p.SetJWKSURI("http://keys.example.test/jwks") }, time.Minute, "not an https URL"},
		{"key set fetch fails", func(p *oidc.FakeProvider) { p.SetFailJWKS(true) }, time.Minute, "fetch the key set"},
		// A deadline error is the expected result whichever request it cuts off, so a short
		// timeout cannot make this case flaky.
		{"key set fetch hangs", func(p *oidc.FakeProvider) { p.SetHang(true) }, 20 * time.Millisecond, "deadline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := oidc.NewFakeProvider(t, audience)
			tt.arrange(p)

			_, err := oidc.NewVerifier(context.Background(), oidc.Settings{Issuer: p.URL, Audience: audience, Timeout: tt.timeout}, p.Client(), time.Now, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestVerifier_ANameFromTheUsernameClaimOrUserinfoIsCachedAndFailuresAreRemembered(t *testing.T) {
	t.Parallel()
	p := oidc.NewFakeProvider(t, audience)
	clk := newClock()
	p.SetClock(clk.Now)
	v, err := oidc.NewVerifier(context.Background(), oidc.Settings{Issuer: p.URL, Audience: audience, Timeout: 2 * time.Second}, p.Client(), clk.Now, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	require.NoError(t, err)
	bearer := func(sub, name string) string {
		return "Bearer " + p.Sign(p.KeyID(), p.Claims(sub, name, time.Hour))
	}
	who := func(auth string) string {
		_, name, reason := v.Authenticate(context.Background(), auth)
		require.Empty(t, reason)
		return name
	}

	assert.Equal(t, "ann", who(bearer("s1", "ann")), "a claim needs no userinfo")
	assert.Zero(t, p.UserinfoCalls())

	p.SetUserinfo("bob", false)
	assert.Equal(t, "bob", who(bearer("s2", "")))
	assert.Equal(t, "bob", who(bearer("s2", "")))
	assert.Equal(t, 1, p.UserinfoCalls(), "the answer is kept")

	p.SetUserinfo("", true)
	assert.Empty(t, who(bearer("s3", "")))
	assert.Empty(t, who(bearer("s3", "")))
	assert.Equal(t, 2, p.UserinfoCalls(), "a failure is kept too")
	clk.Advance(time.Minute)
	p.SetUserinfo("cy", false)
	assert.Equal(t, "cy", who(bearer("s3", "")), "asked again after the failure expires")

	p.SetUserinfoSub("someone-else")
	assert.Empty(t, who(bearer("s4", "")), "an answer for another subject is ignored")
	p.SetUserinfoSub("s5")
	assert.Equal(t, "cy", who(bearer("s5", "")), "an answer for the token's own subject is used")
}
