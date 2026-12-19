package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const fakeToken = "tttttttttttttttttttttttttttttttt"

type seen struct {
	mu      sync.Mutex
	headers []string
}

func (s *seen) record(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headers = append(s.headers, r.Header.Get("Authorization"))
}

func (s *seen) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.headers...)
}

func TestTokenClient_SendsTheHeaderOnEveryRequestToTheConfiguredHost(t *testing.T) {
	t.Parallel()
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.record(r)
		_, _ = w.Write([]byte(`{"repos":[]}`))
	}))
	t.Cleanup(srv.Close)
	httpClient, err := api.NewTokenClient(srv.URL, fakeToken, nil)
	require.NoError(t, err)
	client := api.NewClient(srv.URL, httpClient, testsupport.PatientTimeout, testsupport.PatientTimeout)

	_, err = client.ListRepos(context.Background())
	require.NoError(t, err)
	_, err = client.ListRepos(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{"Bearer " + fakeToken, "Bearer " + fakeToken}, got.all())
}

func TestTokenClient_ARedirectToAnotherHostDoesNotCarryTheToken(t *testing.T) {
	t.Parallel()
	var other seen
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		other.record(r)
		_, _ = w.Write([]byte(`{"repos":[]}`))
	}))
	t.Cleanup(elsewhere.Close)
	var first seen
	configured := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first.record(r)
		http.Redirect(w, r, elsewhere.URL+"/repos", http.StatusFound)
	}))
	t.Cleanup(configured.Close)
	httpClient, err := api.NewTokenClient(configured.URL, fakeToken, nil)
	require.NoError(t, err)

	_, err = api.NewClient(configured.URL, httpClient, testsupport.PatientTimeout, testsupport.PatientTimeout).ListRepos(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{"Bearer " + fakeToken}, first.all())
	assert.Equal(t, []string{""}, other.all())
}

func TestClient_AnyUnauthorizedAnswerIsTheRejectedTokenError(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{"utena body": `{"error":{"category":"unauthorized","message":"x"}}`, "proxy body": "<html>nope</html>", "empty": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(body))
			}))
			t.Cleanup(srv.Close)

			_, err := api.NewClient(srv.URL, http.DefaultClient, testsupport.PatientTimeout, testsupport.PatientTimeout).ListRepos(context.Background())

			var apiErr *api.Error
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, apperror.Unauthorized, apiErr.Category)
			assert.Equal(t, "the utena server rejected the token; set it with utena config set token", apiErr.Message)
		})
	}
}

func TestCheckServerURL_PlainHTTPIsOnlyForLoopback(t *testing.T) {
	t.Parallel()
	tests := []struct {
		url string
		ok  bool
	}{
		{"http://localhost:7400", true},
		{"http://127.0.0.1:7400", true},
		{"http://127.1.2.3", true},
		{"http://[::1]:7400", true},
		{"https://example.com", true},
		{"https://192.168.0.200", true},
		{"http://example.com", false},
		{"http://192.168.0.200:7400", false},
		{"http://10.0.0.1", false},
		{"http://localhost.example.com", false},
		{"http://127.0.0.1.example.com", false},
		{"http://[2001:db8::1]", false},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			t.Parallel()
			err := api.CheckServerURL(tt.url)
			if tt.ok {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, api.ErrInsecureServer)
		})
	}
}
