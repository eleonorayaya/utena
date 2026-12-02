package health_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func get(t *testing.T, db *database.DB) (*http.Response, string, time.Duration) {
	t.Helper()
	logger := testsupport.Logger()
	srv := httptest.NewServer(server.NewRouter(logger, health.NewController(health.NewService(db), logger)))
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
		// A SQLite file answers SELECT 1 unless no connection is free: hold the whole pool.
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
