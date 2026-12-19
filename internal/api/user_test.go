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

func headersOf(t *testing.T, mk func(c *api.Client) *api.Client) http.Header {
	t.Helper()
	var got http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte(`{"repos":[]}`))
	}))
	t.Cleanup(srv.Close)
	client := mk(api.NewClient(srv.URL, srv.Client(), time.Second, time.Second))
	_, err := client.ListRepos(context.Background())
	require.NoError(t, err)
	return got
}

func TestClient_SendsTheUserHeaderForAPerson(t *testing.T) {
	t.Parallel()

	h := headersOf(t, func(c *api.Client) *api.Client { return c.AsUser("ann") })

	assert.Equal(t, "ann", h.Get(api.UserHeader))
	assert.Empty(t, h.Get(api.CallerHeader))
}

func TestClient_AnAgentSendsOnlyTheAgentHeader(t *testing.T) {
	t.Parallel()

	h := headersOf(t, func(c *api.Client) *api.Client { return c.AsUser("ann").As("w1", "a1", "") })

	assert.Equal(t, "w1.a1", h.Get(api.CallerHeader))
	assert.Empty(t, h.Get(api.UserHeader))
}

func TestClient_SendsNoUserHeaderForAnEmptyOrBadName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"", "a b", "-x"} {
		h := headersOf(t, func(c *api.Client) *api.Client { return c.AsUser(name) })
		assert.Empty(t, h.Get(api.UserHeader), name)
	}
}

func TestOSUsername_IsAValidPersonNameOrNothing(t *testing.T) {
	t.Parallel()
	api.OSUsername()
	if name := api.OSUsername(); name != "" {
		assert.Regexp(t, api.PersonPattern(), name)
	}
}
