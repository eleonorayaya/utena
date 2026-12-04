package server_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/oidc"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

var (
	_ server.Controller = (*oidc.Controller)(nil)
	_ server.OpenPather = (*oidc.Controller)(nil)
)

func loginHandler(t *testing.T, audience string) http.Handler {
	t.Helper()
	p := oidc.NewFakeProvider(t, audience)
	logger := testsupport.Logger()
	v, err := oidc.NewVerifier(context.Background(), oidc.Settings{Issuer: p.URL, Audience: audience, Timeout: 2 * time.Second}, p.Client(), time.Now, logger)
	require.NoError(t, err)
	clientID := "utena"
	c, err := oidc.NewController(api.ResourceMetadata{
		Resource:               audience,
		AuthorizationServers:   []string{p.URL},
		BearerMethodsSupported: []string{"header"},
		UtenaClientID:          &clientID,
	}, logger)
	require.NoError(t, err)
	things := testController{routes: func(r chi.Router) {
		r.Get("/things", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}}
	return server.NewAuthHandler(logger, v, things, c)
}

func TestNewAuthHandler_AnOpenPathControllerServesItsDocumentWithNoCredentialAtEveryPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		audience string
		paths    []string
	}{
		{"an audience with a path", "https://h.example.test/api", []string{api.WellKnownPath("https://h.example.test/api"), api.WellKnownPath("https://h.example.test")}},
		{"an audience with no path", "https://h.example.test", []string{api.WellKnownPath("https://h.example.test")}},
		{"an audience path with a space", "https://h.example.test/a b", []string{api.WellKnownPath("https://h.example.test/a b"), api.WellKnownPath("https://h.example.test")}},
		{"an audience path with an escaped slash", "https://h.example.test/a%2Fb", []string{api.WellKnownPath("https://h.example.test/a%2Fb"), api.WellKnownPath("https://h.example.test")}},
		{"an audience path with a star", "https://h.example.test/a*b", []string{api.WellKnownPath("https://h.example.test/a*b"), api.WellKnownPath("https://h.example.test")}},
		{"an audience with a trailing slash", "https://h.example.test/api/", []string{api.WellKnownPath("https://h.example.test/api/"), api.WellKnownPath("https://h.example.test")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handler := loginHandler(t, tt.audience)

			for _, path := range tt.paths {
				rec := send(t, handler, "GET", path, "")
				require.Equal(t, 200, rec.Code, path)
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				var doc map[string]any
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
				assert.Equal(t, tt.audience, doc["resource"])
				assert.Equal(t, []any{"header"}, doc["bearer_methods_supported"])
				assert.Equal(t, "utena", doc["utena_client_id"])
				assert.Len(t, doc["authorization_servers"], 1)
				assert.Len(t, doc, 4)
				assert.Equal(t, 401, send(t, handler, "POST", path, "").Code)
				assert.Equal(t, 401, send(t, handler, "GET", path+"/", "").Code)
				assert.Equal(t, 401, send(t, handler, "GET", path+"/x", "").Code)
			}
			assert.Equal(t, 401, send(t, handler, "GET", "/things", "").Code)
			assert.Equal(t, 401, send(t, handler, "GET", "/.well-known/oauth-protected-resource/other", "").Code)
		})
	}
}

func TestNewAuthHandler_OnlyAControllerThatImplementsOpenPatherOpensAPath(t *testing.T) {
	t.Parallel()
	plain := testController{routes: func(r chi.Router) {
		r.Get(api.WellKnownPath("https://h.example.test/api"), func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}}
	handler := server.NewHandler(slog.New(slog.DiscardHandler), testsupport.Token, plain)

	assert.Equal(t, 401, send(t, handler, "GET", api.WellKnownPath("https://h.example.test/api"), "").Code)
}

func TestNewHandler_InTokenModeTheWellKnownPathsAreRefused(t *testing.T) {
	t.Parallel()
	logger := testsupport.Logger()
	handler := server.NewHandler(logger, testsupport.Token, realControllers(t, logger)...)

	assert.Equal(t, 401, send(t, handler, "GET", api.WellKnownPath("https://h.example.test/api"), "").Code)
	assert.Equal(t, 401, send(t, handler, "GET", api.WellKnownPath("https://h.example.test"), "").Code)
}
