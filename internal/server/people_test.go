package server_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/oidc"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const readyTask = `[{"id":"ut-1.1","title":"T","status":"open","issue_type":"task","labels":["project:alpha"]}]`

type peopleWorld struct {
	p       *oidc.FakeProvider
	v       *oidc.Verifier
	handler http.Handler
	work    *testsupport.Work
	db      *database.DB
	logs    *bytes.Buffer
}

func newPeopleWorld(t *testing.T) *peopleWorld {
	t.Helper()
	p := oidc.NewFakeProvider(t, oidcAudience)
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	v, err := oidc.NewVerifier(context.Background(), oidc.Settings{Issuer: p.URL, Audience: oidcAudience, Timeout: 2 * time.Second}, p.Client(), time.Now, logger)
	require.NoError(t, err)
	w := testsupport.NewWork(t)
	db := testsupport.NewMigratedDB(t)
	// The items here are made without the event grants a real create writes, so this pins log mode: the checks themselves are tested in internal/e2e, in both modes.
	controllers := testsupport.ControllersWith(db, logger, w.Client, artifact.NewFakeObjects(), grant.ModeLog)
	return &peopleWorld{p: p, v: v, handler: server.NewAuthHandler(logger, v, controllers...), work: w, db: db, logs: logs}
}

// know makes a person someone the server has seen sign in.
func (w *peopleWorld) know(t *testing.T, name string) {
	t.Helper()
	require.NoError(t, w.db.Gorm().Create(&model.Person{Name: name, FirstSeen: time.Now(), LastSeen: time.Now()}).Error)
}

func (w *peopleWorld) login(sub, username string) string {
	return "Bearer " + w.p.Sign(w.p.KeyID(), w.p.Claims(sub, username, time.Hour))
}

func (w *peopleWorld) request(t *testing.T, method, path, authorization, caller, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", authorization)
	if caller != "" {
		req.Header.Set(api.CallerHeader, caller)
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

func (w *peopleWorld) actors() []string {
	var out []string
	for _, c := range w.work.Shim.Calls() {
		out = append(out, c.Args[1])
	}
	return out
}

func TestRequireAuth_StoresTheSubjectAndTheUsernameOnlyWhenTheyAreThere(t *testing.T) {
	t.Parallel()
	w := newPeopleWorld(t)
	var got []string
	handler := server.RequireAuth(slog.New(slog.DiscardHandler), w.v, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		got = []string{api.Subject(r.Context()), api.Username(r.Context())}
		rw.WriteHeader(http.StatusOK)
	}), nil)

	assert.Equal(t, 200, send(t, handler, "GET", "/x", w.login("user-1", "ann")).Code)
	assert.Equal(t, []string{"user-1", "ann"}, got)
	assert.Equal(t, 200, send(t, handler, "GET", "/x", w.login("user-2", "")).Code)
	assert.Equal(t, []string{"user-2", ""}, got)

	tokenHandler := server.NewHandler(slog.New(slog.DiscardHandler), testsupport.Token, testController{routes: func(r chi.Router) {
		r.Get("/x", func(rw http.ResponseWriter, r *http.Request) {
			got = []string{api.Subject(r.Context()), api.Username(r.Context())}
			rw.WriteHeader(http.StatusOK)
		})
	}})
	assert.Equal(t, 200, send(t, tokenHandler, "GET", "/x", "Bearer "+testsupport.Token).Code)
	assert.Equal(t, []string{"", ""}, got)
}

func TestWorkCaller_ALoginIsThePersonItsUsernameNames(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		sub, username, actor string
	}{
		"the preferred username":                   {"user-1", "ann", "person:ann"},
		"the subject when there is no username":    {"user-1", "", "person:user-1"},
		"the subject when the username is refused": {"user-1", "a b", "person:user-1"},
		"a name with dots and an at sign":          {"user-1", "ann.lee@site", "person:ann.lee@site"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newPeopleWorld(t)
			w.work.Shim.Reply("[]", "", 0)

			rec := w.request(t, "GET", "/work?mine=true", w.login(tc.sub, tc.username), "", "")

			assert.Equal(t, 200, rec.Code, rec.Body.String())
			assert.Equal(t, []string{tc.actor}, w.actors())
		})
	}
}

func TestWorkCaller_ALoginWithNoUsableNameIs401AndTheLogSaysSo(t *testing.T) {
	t.Parallel()
	w := newPeopleWorld(t)

	rec := w.request(t, "GET", "/work?mine=true", w.login("a b", "c d"), "", "")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Empty(t, w.actors())
	assert.Contains(t, w.logs.String(), "the login has no usable name")
	assert.Contains(t, w.logs.String(), "status=401")
}

func TestWorkCaller_TheAgentHeaderWinsOverTheLogin(t *testing.T) {
	t.Parallel()
	w := newPeopleWorld(t)

	bad := w.request(t, "GET", "/work?mine=true", w.login("a b", "c d"), "not-an-agent", "")
	unknown := w.request(t, "GET", "/work?mine=true", w.login("user-1", "ann"), "ws.ghost", "")

	assert.Equal(t, http.StatusBadRequest, bad.Code, bad.Body.String())
	assert.Equal(t, http.StatusNotFound, unknown.Code, unknown.Body.String())
	assert.Empty(t, w.actors())
}

func TestWorkAssign_APersonHoldsAReadyTaskAsTheyAreNamed(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		person, actor string
	}{
		"a name":     {"bob", "person:bob"},
		"me":         {"me", "person:ann"},
		"the owner":  {"owner", "owner"},
		"a long one": {"bob.smith", "person:bob.smith"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newPeopleWorld(t)
			w.know(t, "bob")
			w.know(t, "bob.smith")
			w.work.Shim.ReplyFor("show", readyTask, "", 0)

			rec := w.request(t, "POST", "/work/ut-1.1/assign", w.login("user-1", "ann"), "", `{"person":"`+tc.person+`"}`)

			assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
			calls := w.work.Shim.Calls()
			require.Len(t, calls, 2)
			assert.Equal(t, "owner", calls[0].Args[1])
			assert.Equal(t, []string{"update", "ut-1.1", "--claim"}, calls[1].Args[4:])
			assert.Equal(t, tc.actor, calls[1].Args[1])
		})
	}
}

func TestWorkAssign_APersonIsRefusedBeforeAnyClaim(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		body   string
		show   string
		status int
	}{
		"a goal":                   {`{"person":"bob"}`, `[{"id":"ut-1","title":"T","status":"open","issue_type":"epic"}]`, http.StatusConflict},
		"a task that is not ready": {`{"person":"bob"}`, `[{"id":"ut-1.1","title":"T","status":"in_progress","issue_type":"task"}]`, http.StatusConflict},
		"a person and a workspace": {`{"person":"bob","workspace":"ws-a"}`, readyTask, http.StatusBadRequest},
		"a bad name":               {`{"person":"-bob"}`, readyTask, http.StatusBadRequest},
		"an unknown field":         {`{"people":"bob"}`, readyTask, http.StatusBadRequest},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newPeopleWorld(t)
			w.work.Shim.ReplyFor("show", tc.show, "", 0)

			rec := w.request(t, "POST", "/work/ut-1.1/assign", w.login("user-1", "ann"), "", tc.body)

			assert.Equal(t, tc.status, rec.Code, rec.Body.String())
			for _, call := range w.work.Shim.Calls() {
				assert.NotContains(t, call.Args, "--claim")
			}
		})
	}
}
