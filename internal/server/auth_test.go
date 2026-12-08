package server_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const unauthorizedBody = `{"error":{"category":"unauthorized","message":"missing or invalid token"}}`

func realControllers(t *testing.T, logger *slog.Logger) []server.Controller {
	t.Helper()
	return testsupport.Controllers(testsupport.NewMigratedDB(t), logger, testsupport.NewWork(t).Client, artifact.NewFakeObjects())
}

type route struct{ method, path string }

func routesOf(t *testing.T, controllers []server.Controller) []route {
	t.Helper()
	var out []route
	for _, c := range controllers {
		err := chi.Walk(c.Routes(), func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			path = strings.NewReplacer("{name}", "x", "{workspace}", "x", "{repo}", "x", "{agent}", "x").Replace(path)
			out = append(out, route{method, path})
			return nil
		})
		require.NoError(t, err)
	}
	return out
}

func send(t *testing.T, h http.Handler, method, path, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestNewHandler_EveryRouteRefusesAMissingWrongOrMalformedToken(t *testing.T) {
	t.Parallel()
	logger := testsupport.Logger()
	throwaway := testController{routes: func(r chi.Router) {
		r.Get("/never-heard-of-it", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}}
	controllers := append(realControllers(t, logger), throwaway)
	handler := server.NewHandler(logger, testsupport.Token, controllers...)

	routes := routesOf(t, controllers)
	require.NotEmpty(t, routes)
	require.Contains(t, routes, route{"DELETE", "/workspaces/x/agents/x"})
	routes = append(routes, route{"GET", "/no/such/route"}, route{"PATCH", "/repos"}, route{"DELETE", "/hosts"})
	headers := map[string]string{
		"missing":          "",
		"wrong":            "Bearer " + strings.Repeat("x", 32),
		"wrong prefix":     "Bearer " + testsupport.Token[:31],
		"too long":         "Bearer " + testsupport.Token + "x",
		"empty bearer":     "Bearer ",
		"no scheme":        testsupport.Token,
		"other scheme":     "Basic " + testsupport.Token,
		"scheme only":      "Bearer",
		"extra whitespace": "Bearer  " + testsupport.Token,
	}
	for _, rt := range routes {
		if rt.method == "GET" && rt.path == "/healthz" {
			continue
		}
		for name, header := range headers {
			rec := send(t, handler, rt.method, rt.path, header)
			assert.Equal(t, 401, rec.Code, "%s %s %s", rt.method, rt.path, name)
			assert.JSONEq(t, unauthorizedBody, rec.Body.String(), "%s %s %s", rt.method, rt.path, name)
			assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"), "%s %s %s", rt.method, rt.path, name)
		}
	}
}

func TestNewHandler_AControllerTheAuthCodeNeverHeardOfIsCoveredAndReachableWithTheToken(t *testing.T) {
	t.Parallel()
	throwaway := testController{routes: func(r chi.Router) {
		r.Get("/never-heard-of-it", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}}
	handler := server.NewHandler(testsupport.Logger(), testsupport.Token, throwaway)

	assert.Equal(t, 401, send(t, handler, "GET", "/never-heard-of-it", "").Code)
	assert.Equal(t, http.StatusTeapot, send(t, handler, "GET", "/never-heard-of-it", "Bearer "+testsupport.Token).Code)
	assert.Equal(t, http.StatusTeapot, send(t, handler, "GET", "/never-heard-of-it", "bEaReR "+testsupport.Token).Code)
}

func TestNewHandler_OnlyGetHealthzIsOpen(t *testing.T) {
	t.Parallel()
	logger := testsupport.Logger()
	handler := server.NewHandler(logger, testsupport.Token, realControllers(t, logger)...)

	open := send(t, handler, "GET", "/healthz", "")
	assert.Equal(t, 200, open.Code)
	assert.JSONEq(t, `{"status":"ok"}`, open.Body.String())
	for _, rt := range []route{{"POST", "/healthz"}, {"HEAD", "/healthz"}, {"GET", "/healthz/x"}, {"GET", "/healthz/"}, {"GET", "/%68ealthz"}, {"GET", "/Healthz"}} {
		rec := send(t, handler, rt.method, rt.path, "")
		assert.Equal(t, 401, rec.Code, "%s %s", rt.method, rt.path)
	}
}

func TestNewHandler_TheRightTokenReachesEveryControllerWithItsOldBehavior(t *testing.T) {
	t.Parallel()
	logger := testsupport.Logger()
	handler := server.NewHandler(logger, testsupport.Token, realControllers(t, logger)...)
	auth := "Bearer " + testsupport.Token

	hosts := send(t, handler, "GET", "/hosts", auth)
	assert.Equal(t, 200, hosts.Code)
	assert.JSONEq(t, `{"hosts":[]}`, hosts.Body.String())
	workspaces := send(t, handler, "GET", "/workspaces", auth)
	assert.Equal(t, 200, workspaces.Code)
	assert.Contains(t, workspaces.Body.String(), "workspaces")
	assert.Equal(t, 404, send(t, handler, "GET", "/workspaces/nope", auth).Code)
	assert.Equal(t, 404, send(t, handler, "GET", "/hosts/nope", auth).Code)
	assert.Equal(t, 404, send(t, handler, "GET", "/no/such/route", auth).Code)
	assert.Equal(t, 400, send(t, handler, "PATCH", "/repos", auth).Code)
	assert.Equal(t, 200, send(t, handler, "GET", "/healthz", auth).Code)

	added := send(t, handler, "POST", "/repos", auth)
	assert.Equal(t, 400, added.Code)
	req := httptest.NewRequest("POST", "/repos", strings.NewReader(`{"name":"api","url":"/r/api"}`))
	req.Header.Set("Authorization", auth)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, 201, rec.Code)
	list := send(t, handler, "GET", "/repos", auth)
	assert.Equal(t, 200, list.Code)
	assert.Contains(t, list.Body.String(), `"name":"api"`)
}

func TestNewHandler_NoLogLineOrBodyHoldsTheTokenOrTheWrongOneSent(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	handler := server.NewHandler(logger, testsupport.Token, realControllers(t, logger)...)
	wrong := strings.Repeat("w", 31) + "z"

	var bodies []string
	for _, header := range []string{"", "Bearer " + wrong, "Basic " + wrong, wrong, "Bearer " + testsupport.Token} {
		for _, rt := range []route{{"GET", "/hosts"}, {"GET", "/workspaces"}, {"POST", "/workspaces/x/agents"}, {"GET", "/nope"}, {"POST", "/healthz"}, {"GET", "/healthz"}} {
			rec := send(t, handler, rt.method, rt.path, header)
			body, err := io.ReadAll(rec.Body)
			require.NoError(t, err)
			bodies = append(bodies, string(body))
			for k, v := range rec.Header() {
				bodies = append(bodies, k+strings.Join(v, ","))
			}
		}
	}

	all := logs.String() + strings.Join(bodies, "\n")
	assert.NotContains(t, all, testsupport.Token)
	assert.NotContains(t, all, wrong)
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "token=missing")
	assert.Contains(t, logs.String(), "token=wrong")
}
