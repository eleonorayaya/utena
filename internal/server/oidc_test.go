package server_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/oidc"
	"github.com/eleonorayaya/utena/internal/server"
)

const oidcAudience = "https://record.example.test/api"

type oidcWorld struct {
	p       *oidc.FakeProvider
	handler http.Handler
	logs    *bytes.Buffer
}

func newOIDCWorld(t *testing.T) *oidcWorld {
	t.Helper()
	p := oidc.NewFakeProvider(t, oidcAudience)
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	v, err := oidc.NewVerifier(context.Background(), oidc.Settings{Issuer: p.URL, Audience: oidcAudience, Timeout: 2 * time.Second}, p.Client(), time.Now, logger)
	require.NoError(t, err)
	routes := testController{routes: func(r chi.Router) {
		r.Get("/things", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
		r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	}}
	return &oidcWorld{p: p, handler: server.NewAuthHandler(logger, v, routes), logs: logs}
}

func TestNewAuthHandler_AValidTokenReachesTheRouterAndTheRequestLogNamesTheSubject(t *testing.T) {
	t.Parallel()
	w := newOIDCWorld(t)

	rec := send(t, w.handler, "GET", "/things", "Bearer "+w.p.Token("user-1"))

	assert.Equal(t, http.StatusTeapot, rec.Code)
	assert.Contains(t, w.logs.String(), "sub=user-1")
	assert.Contains(t, w.logs.String(), "msg=request")
}

func TestNewAuthHandler_ARefusedTokenGets401WithItsReasonLoggedAndNeverTheToken(t *testing.T) {
	t.Parallel()
	w := newOIDCWorld(t)
	good := w.p.Token("user-1")
	expired := w.p.Sign(w.p.KeyID(), func() map[string]any {
		c := w.p.Claims("user-1", "", time.Hour)
		c["exp"] = time.Now().Add(-time.Hour).Unix()
		return c
	}())
	tests := []struct {
		name   string
		header string
		reason string
	}{
		{"no header", "", "missing"},
		{"two segments", "Bearer " + strings.Join(strings.Split(good, ".")[:2], "."), "malformed"},
		{"another key", "Bearer " + oidc.SignJWT(t, w.p.OtherKey(), map[string]any{"alg": "RS256", "kid": w.p.KeyID()}, w.p.Claims("user-1", "", time.Hour)), "signature"},
		{"expired", "Bearer " + expired, "expired"},
		{"the shared token style", "Bearer " + strings.Repeat("t", 32), "malformed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w.logs.Reset()
			rec := send(t, w.handler, "GET", "/things", tt.header)

			assert.Equal(t, 401, rec.Code)
			assert.JSONEq(t, unauthorizedBody, rec.Body.String())
			assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
			assert.Contains(t, w.logs.String(), "level=WARN")
			assert.Contains(t, w.logs.String(), "token="+tt.reason)
			if secret := strings.TrimPrefix(tt.header, "Bearer "); secret != "" {
				assert.NotContains(t, w.logs.String(), secret)
			}
		})
	}
}

func TestNewAuthHandler_HealthzIsOpenWithNoCredentialInBothModes(t *testing.T) {
	t.Parallel()
	w := newOIDCWorld(t)
	tokenHandler := server.NewHandler(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), strings.Repeat("t", 32), testController{routes: func(r chi.Router) {
		r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	}})

	assert.Equal(t, 200, send(t, w.handler, "GET", "/healthz", "").Code)
	assert.Equal(t, 200, send(t, tokenHandler, "GET", "/healthz", "").Code)
	assert.Equal(t, 401, send(t, w.handler, "POST", "/healthz", "").Code)
}

func TestNewAuthHandler_TheSharedTokenIsNotAcceptedInOIDCMode(t *testing.T) {
	t.Parallel()
	w := newOIDCWorld(t)

	assert.Equal(t, 401, send(t, w.handler, "GET", "/things", "Bearer "+strings.Repeat("t", 32)).Code)
}
