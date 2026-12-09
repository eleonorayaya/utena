package oidc

import (
	"cmp"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const (
	leeway = 30 * time.Second

	ReasonMissing   = "missing"
	ReasonMalformed = "malformed"
	ReasonSignature = "signature"
	ReasonIssuer    = "issuer"
	ReasonAudience  = "audience"
	ReasonExpired   = "expired"
)

type Settings struct {
	Issuer   string
	Audience string
	Timeout  time.Duration
}

type Verifier struct {
	issuer   string
	audience string
	keys     *keySet
	userinfo *userinfo
}

func NewVerifier(ctx context.Context, s Settings, hc *http.Client, now func() time.Time, logger *slog.Logger) (*Verifier, error) {
	discoverCtx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	meta, err := Discover(discoverCtx, hc, s.Issuer)
	if err != nil {
		return nil, err
	}
	if !IsHTTPS(meta.JWKSURI) {
		return nil, fmt.Errorf("discover %s: jwks_uri %q is not an https URL", s.Issuer, meta.JWKSURI)
	}
	keys := newKeySet(meta.JWKSURI, hc, s.Timeout, now, logger)
	if err := keys.load(ctx); err != nil {
		return nil, err
	}
	v := &Verifier{issuer: s.Issuer, audience: s.Audience, keys: keys}
	if IsHTTPS(meta.UserinfoEndpoint) {
		v.userinfo = newUserinfo(meta.UserinfoEndpoint, hc, s.Timeout, now)
	}
	return v, nil
}

type header struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type claims struct {
	Iss               string          `json:"iss"`
	Sub               string          `json:"sub"`
	PreferredUsername string          `json:"preferred_username"`
	Username          string          `json:"username"`
	Aud               json.RawMessage `json:"aud"`
	Exp               *float64        `json:"exp"`
	Nbf               *float64        `json:"nbf"`
}

func bearer(h string) (string, bool) {
	scheme, value, found := strings.Cut(h, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || value == "" {
		return "", false
	}
	return value, true
}

func decodeSegment(seg string, into any) bool {
	data, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, into) == nil
}

func (v *Verifier) Authenticate(ctx context.Context, authorization string) (subject, username, reason string) {
	if authorization == "" {
		return "", "", ReasonMissing
	}
	token, ok := bearer(authorization)
	if !ok {
		return "", "", ReasonMalformed
	}
	segments := strings.Split(token, ".")
	if len(segments) != 3 {
		return "", "", ReasonMalformed
	}
	var h header
	if !decodeSegment(segments[0], &h) || h.Alg != "RS256" || h.Kid == "" {
		return "", "", ReasonMalformed
	}
	var c claims
	if !decodeSegment(segments[1], &c) {
		return "", "", ReasonMalformed
	}
	sig, err := base64.RawURLEncoding.DecodeString(segments[2])
	if err != nil {
		return "", "", ReasonMalformed
	}
	entry, found := v.keys.lookup(ctx, h.Kid)
	if !found || entry.kty != keyTypeRSA || entry.rsa == nil {
		return "", "", ReasonSignature
	}
	digest := sha256.Sum256([]byte(segments[0] + "." + segments[1]))
	if rsa.VerifyPKCS1v15(entry.rsa, crypto.SHA256, digest[:], sig) != nil {
		return "", "", ReasonSignature
	}
	subject, username, reason = v.checkClaims(c)
	if reason == "" && username == "" {
		username = v.userinfo.username(ctx, subject, token)
	}
	return subject, username, reason
}

func (v *Verifier) checkClaims(c claims) (subject, username, reason string) {
	if c.Iss != v.issuer {
		return "", "", ReasonIssuer
	}
	if !audienceHas(c.Aud, v.audience) {
		return "", "", ReasonAudience
	}
	if c.Exp == nil || c.Sub == "" {
		return "", "", ReasonMalformed
	}
	now := v.keys.now()
	if !now.Before(epoch(*c.Exp).Add(leeway)) {
		return "", "", ReasonExpired
	}
	if c.Nbf != nil && epoch(*c.Nbf).Add(-leeway).After(now) {
		return "", "", ReasonExpired
	}
	return c.Sub, cmp.Or(c.PreferredUsername, c.Username), ""
}

func epoch(seconds float64) time.Time {
	return time.Unix(0, int64(seconds*float64(time.Second)))
}

func audienceHas(raw json.RawMessage, want string) bool {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one == want
	}
	var many []string
	if json.Unmarshal(raw, &many) != nil {
		return false
	}
	for _, a := range many {
		if a == want {
			return true
		}
	}
	return false
}
