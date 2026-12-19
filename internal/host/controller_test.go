package host_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	h := newHarness(t)
	logger := testsupport.Logger()
	srv := httptest.NewServer(server.NewRouter(logger, host.NewController(h.service, logger)))
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, srv *httptest.Server, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, sb.String()
}

func TestController_RoutesReturnTheSpecifiedBodies(t *testing.T) {
	t.Parallel()
	srv := newServer(t)

	status, body := do(t, srv, "GET", "/hosts", "")
	assert.Equal(t, 200, status)
	assert.JSONEq(t, `{"hosts":[]}`, body)

	status, body = do(t, srv, "POST", "/hosts", `{"name":"b","endpoint":"unix:///b.sock"}`)
	assert.Equal(t, 201, status)
	assert.JSONEq(t, `{"host":{"name":"b","endpoint":"unix:///b.sock"}}`, body)
	status, _ = do(t, srv, "POST", "/hosts", `{"name":"a","endpoint":"ssh://u@a"}`)
	assert.Equal(t, 201, status)

	status, body = do(t, srv, "GET", "/hosts", "")
	assert.Equal(t, 200, status)
	assert.JSONEq(t, `{"hosts":[{"name":"a","endpoint":"ssh://u@a"},{"name":"b","endpoint":"unix:///b.sock"}]}`, body)

	status, body = do(t, srv, "GET", "/hosts/a", "")
	assert.Equal(t, 200, status)
	assert.JSONEq(t, `{"host":{"name":"a","endpoint":"ssh://u@a"}}`, body)

	status, body = do(t, srv, "DELETE", "/hosts/a", "")
	assert.Equal(t, 204, status)
	assert.Empty(t, body)
}

func TestController_RendersErrorBodies(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	_, _ = do(t, srv, "POST", "/hosts", `{"name":"a","endpoint":"unix:///a.sock"}`)

	tests := []struct {
		name, method, path, body string
		status                   int
		category                 string
	}{
		{"duplicate", "POST", "/hosts", `{"name":"a","endpoint":"unix:///x.sock"}`, 409, "conflict"},
		{"bad name", "POST", "/hosts", `{"name":"Bad_Name","endpoint":"unix:///x.sock"}`, 400, "invalid"},
		{"bad endpoint", "POST", "/hosts", `{"name":"x","endpoint":"ssh://u:p@h"}`, 400, "invalid"},
		{"not json", "POST", "/hosts", `nope`, 400, "invalid"},
		{"unknown field", "POST", "/hosts", `{"name":"x","endpoint":"unix:///x.sock","extra":1}`, 400, "invalid"},
		{"get unknown", "GET", "/hosts/nosuch", "", 404, "not_found"},
		{"get bad name", "GET", "/hosts/Bad_Name", "", 400, "invalid"},
		{"delete unknown", "DELETE", "/hosts/nosuch", "", 404, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := do(t, srv, tt.method, tt.path, tt.body)

			assert.Equal(t, tt.status, status)
			assert.Contains(t, body, `"category":"`+tt.category+`"`)
		})
	}
}
