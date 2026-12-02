package testsupport

import (
	"context"
	"database/sql"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/database"
)

// HoldWriteLock takes the write lock of a SQLite database from a second
// connection (BEGIN IMMEDIATE) and keeps it until the returned function is
// called or the test ends.
func HoldWriteLock(t testing.TB, databaseURL string) (release func()) {
	t.Helper()
	target, err := config.ParseDatabaseURL(databaseURL)
	require.NoError(t, err)
	require.Equal(t, config.KindSQLite, target.Kind)
	u := url.URL{Scheme: "file", Path: target.Path, RawQuery: url.Values{"_pragma": {"busy_timeout(5000)"}}.Encode()}
	db, err := sql.Open("sqlite", u.String())
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE")
	require.NoError(t, err)
	var once sync.Once
	release = func() {
		once.Do(func() {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
			_ = conn.Close()
			_ = db.Close()
		})
	}
	t.Cleanup(release)
	return release
}

// OnConnections holds n pooled connections at the same time, each pinned to its
// own *gorm.DB, and runs f on each. The pool cap must be at least n.
func OnConnections(t testing.TB, db *database.DB, n int, f func(g *gorm.DB)) {
	t.Helper()
	var arrived atomic.Int64
	all := make(chan struct{})
	errs := make(chan error, n)
	for range n {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			errs <- db.Gorm().WithContext(ctx).Connection(func(tx *gorm.DB) error {
				if arrived.Add(1) == int64(n) {
					close(all)
				}
				select {
				case <-all:
				case <-ctx.Done():
					return ctx.Err()
				}
				f(tx)
				return nil
			})
		}()
	}
	for range n {
		require.NoError(t, <-errs)
	}
}

// HoldConnections pins n pooled connections until the returned function is
// called or the test ends, so the pool is exhausted when n is its cap.
func HoldConnections(t testing.TB, db *database.DB, n int) (release func()) {
	t.Helper()
	done := make(chan struct{})
	var held atomic.Int64
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = db.Gorm().Connection(func(*gorm.DB) error {
				held.Add(1)
				<-done
				return nil
			})
		}()
	}
	require.Eventually(t, func() bool { return held.Load() == int64(n) }, 10*time.Second, time.Millisecond)
	var once sync.Once
	release = func() {
		once.Do(func() {
			close(done)
			wg.Wait()
		})
	}
	t.Cleanup(release)
	return release
}
