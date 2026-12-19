package api_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestClient_ConfiguredIsAnErrorWithNoServerOrAConfigError(t *testing.T) {
	t.Parallel()

	assert.ErrorIs(t, api.NewClient("", http.DefaultClient, time.Second, time.Second).Configured(), api.ErrNoServer)
	assert.NoError(t, api.NewClient("http://h", http.DefaultClient, time.Second, time.Second).Configured())
	cfgErr := errors.New("config.json: bad")
	unset := api.NewUnsetClient(cfgErr)
	assert.ErrorIs(t, unset.Configured(), cfgErr)
	_, err := unset.ListRepos(context.Background())
	assert.ErrorIs(t, err, cfgErr)
}

func TestClient_TurnsAnErrorBodyBackIntoCategoryAndMessage(t *testing.T) {
	t.Parallel()
	utena := testsupport.NewUtenaServer(t)
	client := api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)
	_, err := client.AddRepo(context.Background(), "api", "/r/api")
	require.NoError(t, err)

	_, err = client.AddRepo(context.Background(), "api", "/r/api")

	var apiErr *api.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, apperror.Conflict, apiErr.Category)
	assert.Equal(t, "repo api already exists", apiErr.Message)
}

func TestClient_RoundTripsEveryCall(t *testing.T) {
	t.Parallel()
	utena := testsupport.NewUtenaServer(t)
	client := api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)
	ctx := context.Background()

	added, err := client.AddRepo(ctx, "api", "https://h/o/api.git")
	require.NoError(t, err)
	assert.Equal(t, api.Repo{Name: "api", URL: "https://h/o/api.git"}, added)
	repos, err := client.ListRepos(ctx)
	require.NoError(t, err)
	assert.Equal(t, []api.Repo{added}, repos)
	got, err := client.RecordCheckout(ctx, "demo", "api")
	require.NoError(t, err)
	assert.Equal(t, added, got)
	assert.Error(t, client.RemoveRepo(ctx, "api"))
	require.NoError(t, client.ClearCheckouts(ctx, "demo"))
	require.NoError(t, client.RemoveRepo(ctx, "api"))
}

func TestClient_ReportsAnUnreachableServerAsANonServiceError(t *testing.T) {
	t.Parallel()
	const down = "http://127.0.0.1:1"

	_, err := api.NewClient(down, testsupport.HTTPClient(down), testsupport.PatientTimeout, testsupport.PatientTimeout).ListRepos(context.Background())

	var apiErr *api.Error
	assert.Error(t, err)
	assert.False(t, errors.As(err, &apiErr))
}

func TestClient_ReportsANonJSONErrorAsAnInternalError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)

	_, err := api.NewClient(srv.URL, http.DefaultClient, testsupport.PatientTimeout, testsupport.PatientTimeout).ListRepos(context.Background())

	var apiErr *api.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, apperror.Internal, apiErr.Category)
}

func TestClient_AStalledServerTimesOut(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { <-done }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(done) })

	errs := make(chan error, 1)
	go func() {
		_, err := api.NewClient(srv.URL, http.DefaultClient, 300*time.Millisecond, 300*time.Millisecond).ListRepos(context.Background())
		errs <- err
	}()

	select {
	case err := <-errs:
		var apiErr *api.Error
		assert.Error(t, err)
		assert.False(t, errors.As(err, &apiErr))
	case <-time.After(3 * time.Second):
		t.Fatal("the call did not return within the timeout plus a margin")
	}
}

func TestClient_AsSendsTheCallerHeaderOnEveryRequestAndTheOriginalSendsNone(t *testing.T) {
	t.Parallel()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.Header.Get(api.CallerHeader))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	t.Cleanup(srv.Close)
	base := api.NewClient(srv.URL, srv.Client(), time.Second, time.Second)

	_, err := base.As("ws", "impl", "").ListWork(context.Background(), api.WorkQuery{})
	require.NoError(t, err)
	_, err = base.As("ws", "impl", "").ListWork(context.Background(), api.WorkQuery{Ready: true})
	require.NoError(t, err)
	_, err = base.ListWork(context.Background(), api.WorkQuery{})
	require.NoError(t, err)

	assert.Equal(t, []string{"GET ws.impl", "GET ws.impl", "GET "}, seen)
}
