package health_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func get(t *testing.T, db *database.DB) (*http.Response, string, time.Duration) {
	t.Helper()
	logger := testsupport.Logger()
	srv := httptest.NewServer(server.NewRouter(logger, health.NewController(health.NewService(health.Database(db)), logger)))
	t.Cleanup(srv.Close)
	start := time.Now()
	resp, err := http.Get(srv.URL + "/healthz")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	buf := make([]byte, 512)
	n, _ := resp.Body.Read(buf)
	return resp, string(buf[:n]), time.Since(start)
}

func TestController_HealthzIsOkWithTheDatabaseUp(t *testing.T) {
	t.Parallel()

	resp, body, _ := get(t, testsupport.NewDB(t))

	assert.Equal(t, 200, resp.StatusCode)
	assert.JSONEq(t, `{"status":"ok"}`, body)
}

func getWithWork(t *testing.T, p health.Probe) (*http.Response, string) {
	t.Helper()
	logger := testsupport.Logger()
	srv := httptest.NewServer(server.NewRouter(logger, health.NewController(health.NewService(health.Database(testsupport.NewDB(t)), health.Check{Name: "work", Probe: p}), logger)))
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL + "/healthz")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, string(body)
}

func TestController_HealthzIsOkWhenTheWorkServiceIsReady(t *testing.T) {
	t.Parallel()

	resp, body := getWithWork(t, health.ProbeFunc(func(context.Context) error { return nil }))

	assert.Equal(t, 200, resp.StatusCode)
	assert.JSONEq(t, `{"status":"ok"}`, body)
}

func TestController_HealthzStaysOkAndReportsTheWorkServiceInTheBodyWhenItIsNotReady(t *testing.T) {
	t.Parallel()
	named := apperror.New(apperror.Unavailable, "the work service (bd serve at 127.0.0.1:31412) is not reachable: is the sidecar running?")
	tests := map[string]struct {
		err    error
		detail string
	}{
		"the sidecar":   {named, "the work service (bd serve at 127.0.0.1:31412) is not reachable: is the sidecar running?"},
		"anything else": {errors.New("boom"), "boom"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			resp, body := getWithWork(t, health.ProbeFunc(func(context.Context) error { return tc.err }))

			assert.Equal(t, 200, resp.StatusCode)
			assert.JSONEq(t, `{"status":"ok","work":{"status":"unavailable","detail":`+strconv.Quote(tc.detail)+`}}`, body)
		})
	}
}

func TestController_HealthzChecksTheDatabaseBeforeTheWorkService(t *testing.T) {
	t.Parallel()
	called := false
	db := testsupport.NewDB(t)
	require.NoError(t, db.Close())
	logger := testsupport.Logger()
	srv := httptest.NewServer(server.NewRouter(logger, health.NewController(health.NewService(health.Database(db), health.Check{Name: "work", Probe: health.ProbeFunc(func(context.Context) error { called = true; return nil })}), logger)))
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/healthz")
	require.NoError(t, err)
	_ = resp.Body.Close()

	assert.Equal(t, 503, resp.StatusCode)
	assert.False(t, called)
}

func TestController_HealthzIs503WithTheConnectionClosed(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	require.NoError(t, db.Close())

	resp, body, _ := get(t, db)

	assert.Equal(t, 503, resp.StatusCode)
	assert.Contains(t, body, `"category":"unavailable"`)
}

func TestController_HealthzIs503WithinTheTimeoutWhenTheDatabaseNeverAnswers(t *testing.T) {
	t.Parallel()
	var db *database.DB
	testsupport.OnDialect(t, testsupport.NewDB(t), testsupport.Arms{
		Postgres: func(t testing.TB) {
			var err error
			db, err = database.NewPostgres(fmt.Sprintf("postgres://u:p@%s/d", testsupport.HangingListener(t)), 300*time.Millisecond, 4, testsupport.Logger())
			require.NoError(t, err)
		},
		SQLite: func(t testing.TB) {
			var err error
			db, err = database.NewSQLite(filepath.Join(t.TempDir(), "record.db"), 300*time.Millisecond, 2, testsupport.Logger())
			require.NoError(t, err)
			testsupport.HoldConnections(t, db, 2)
		},
	})
	t.Cleanup(func() { _ = db.Close() })

	resp, body, took := get(t, db)

	assert.Equal(t, 503, resp.StatusCode)
	assert.Contains(t, body, `"category":"unavailable"`)
	assert.Less(t, took, 3*time.Second)
}

func TestController_HealthzReportsEveryProbeThatIsDownUnderItsName(t *testing.T) {
	t.Parallel()
	logger := testsupport.Logger()
	down := health.ProbeFunc(func(context.Context) error { return errors.New("boom") })
	up := health.ProbeFunc(func(context.Context) error { return nil })
	srv := httptest.NewServer(server.NewRouter(logger, health.NewController(health.NewService(
		health.Database(testsupport.NewDB(t)),
		health.Check{Name: "work", Probe: up},
		health.Check{Name: "artifacts", Probe: down},
	), logger)))
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/healthz")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, 200, resp.StatusCode)
	assert.JSONEq(t, `{"status":"ok","artifacts":{"status":"unavailable","detail":"boom"}}`, string(body))
}
