package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func TestWellKnownPath_InsertsTheSuffixBeforeThePathAndDropsATrailingSlash(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"no path", "https://h.example.test", "/.well-known/oauth-protected-resource"},
		{"a root path", "https://h.example.test/", "/.well-known/oauth-protected-resource"},
		{"a path", "https://h.example.test/api", "/.well-known/oauth-protected-resource/api"},
		{"a trailing slash", "https://h.example.test/api/", "/.well-known/oauth-protected-resource/api"},
		{"a query", "https://h.example.test/api?x=1", "/.well-known/oauth-protected-resource/api"},
		{"a port", "https://h.example.test:8443/a/b", "/.well-known/oauth-protected-resource/a/b"},
		{"a path that needs escaping", "https://h.example.test/a%20b/c%2Fd", "/.well-known/oauth-protected-resource/a%20b/c%2Fd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, api.WellKnownPath(tt.in))
		})
	}
}

func TestWellKnownPath_EqualsTheEscapedPathOfTheRequestTheClientSends(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"https://h.example.test/a%20b/c%2Fd", "https://h.example.test/ü/x"} {
		path := api.WellKnownPath(in)
		req, err := http.NewRequest("GET", "https://h.example.test"+path, nil)
		require.NoError(t, err)
		assert.Equal(t, path, req.URL.EscapedPath(), in)
	}
}

func TestClient_ResourceMetadataDecodesTheReplyIgnoresUnknownMembersAndReturnsTheRejectText(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/denied" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		assert.Empty(t, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"resource":"https://h.example.test/api","authorization_servers":["https://idp.example.test"],"utena_client_id":"c","scopes_supported":["x"]}`))
	}))
	t.Cleanup(srv.Close)
	client := api.NewClientRejecting(srv.URL, srv.Client(), time.Second, time.Second, "no login information")

	doc, err := client.ResourceMetadata(context.Background(), "/ok")
	require.NoError(t, err)
	assert.Equal(t, "https://h.example.test/api", doc.Resource)
	assert.Equal(t, []string{"https://idp.example.test"}, doc.AuthorizationServers)
	require.NotNil(t, doc.UtenaClientID)
	assert.Equal(t, "c", *doc.UtenaClientID)

	_, err = client.ResourceMetadata(context.Background(), "/denied")
	var apiErr *api.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 401, apiErr.Status)
	assert.Equal(t, "no login information", apiErr.Message)
}
