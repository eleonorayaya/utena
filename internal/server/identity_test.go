package server_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type loginAuth struct{ subject, username string }

func (a loginAuth) Authenticate(context.Context, string) (string, string, string) {
	return a.subject, a.username, ""
}

func identityOf(t *testing.T, auth server.Authenticator, userHeader string) string {
	t.Helper()
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "subject="+api.Subject(r.Context())+" username="+api.Username(r.Context()))
	})
	h := server.RequireAuth(testsupport.Logger(), auth, echo, nil)
	req := httptest.NewRequest(http.MethodGet, "/work", nil)
	req.Header.Set("Authorization", "Bearer "+testsupport.Token)
	if userHeader != "" {
		req.Header.Set(api.UserHeader, userHeader)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Body.String()
}

func TestRequireAuth_TokenModeTakesTheUsernameFromTheUserHeader(t *testing.T) {
	t.Parallel()
	token := server.NewTokenAuth(testsupport.Token)

	assert.Equal(t, "subject= username=ann", identityOf(t, token, "ann"))
	assert.Equal(t, "subject= username=a.b@c-d", identityOf(t, token, "a.b@c-d"))
}

func TestRequireAuth_TokenModeWithNoOrABadUserHeaderHasNoUsername(t *testing.T) {
	t.Parallel()
	token := server.NewTokenAuth(testsupport.Token)

	assert.Equal(t, "subject= username=", identityOf(t, token, ""))
	for _, bad := range []string{"-x", "a b", "person:ann"} {
		assert.Equal(t, "subject= username=", identityOf(t, token, bad), bad)
	}
}

func TestRequireAuth_OIDCIgnoresTheUserHeader(t *testing.T) {
	t.Parallel()

	got := identityOf(t, loginAuth{subject: "sub-1", username: "alice"}, "mallory")

	assert.Equal(t, "subject=sub-1 username=alice", got)
}
