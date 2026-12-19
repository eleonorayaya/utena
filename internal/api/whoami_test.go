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
	"github.com/eleonorayaya/utena/internal/apperror"
)

func TestClient_WhoamiDecodesThePrincipal(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/whoami", r.URL.Path)
		assert.Equal(t, http.MethodGet, r.Method)
		_, _ = w.Write([]byte(`{"principal":"person:ann"}`))
	}))
	t.Cleanup(srv.Close)
	client := api.NewClient(srv.URL, srv.Client(), time.Second, time.Second)

	out, err := client.Whoami(context.Background())

	require.NoError(t, err)
	assert.Equal(t, api.WhoamiResponse{Principal: "person:ann"}, out)
}

func TestClient_WhoamiReturnsTheServersError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"category":"not_found","message":"agent ws.ghost is not in the roster"}}`))
	}))
	t.Cleanup(srv.Close)
	client := api.NewClient(srv.URL, srv.Client(), time.Second, time.Second)

	_, err := client.Whoami(context.Background())

	var apiErr *api.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, apperror.NotFound, apiErr.Category)
	assert.Equal(t, "agent ws.ghost is not in the roster", apiErr.Message)
}
