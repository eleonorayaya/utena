package testsupport

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/database"
)

const (
	EnvDatabase    = "UTENA_TEST_DATABASE"
	EnvDatabaseURL = "UTENA_TEST_DATABASE_URL"
)

const (
	DefaultMaxConnections = 4
	DefaultTimeout        = 5 * time.Second
)

// Settings are the pool cap and the database timeout of a test database. A zero
// field means the default.
type Settings struct {
	MaxConnections int
	Timeout        time.Duration
}

func (s Settings) withDefaults() Settings {
	if s.MaxConnections == 0 {
		s.MaxConnections = DefaultMaxConnections
	}
	if s.Timeout == 0 {
		s.Timeout = DefaultTimeout
	}
	return s
}

func Logger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// ParseTestDatabase is the only reader of the value of UTENA_TEST_DATABASE: the
// suite runs against sqlite or postgres, and anything else, or nothing, is an error.
func ParseTestDatabase(value string) (database.Dialect, error) {
	switch value {
	case string(database.SQLite):
		return database.SQLite, nil
	case string(database.Postgres):
		return database.Postgres, nil
	}
	return "", fmt.Errorf("%s must be sqlite or postgres, got %q; run the tests with task test", EnvDatabase, value)
}

func runDialect(t testing.TB) database.Dialect {
	t.Helper()
	d, err := ParseTestDatabase(os.Getenv(EnvDatabase))
	require.NoError(t, err)
	return d
}

// NewDatabaseURL makes a fresh database for the run and returns its URL: a file in
// the test's temporary directory for SQLite, a new database on the test server
// for Postgres.
func NewDatabaseURL(t testing.TB) string {
	t.Helper()
	if runDialect(t) == database.SQLite {
		u := url.URL{Scheme: "sqlite", Path: filepath.Join(t.TempDir(), "record.db")}
		return u.String()
	}
	admin := os.Getenv(EnvDatabaseURL)
	require.NotEmpty(t, admin, "%s must be set; run the tests with task test", EnvDatabaseURL)

	b := make([]byte, 8)
	_, err := rand.Read(b)
	require.NoError(t, err)
	name := "utena_test_" + hex.EncodeToString(b)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := sql.Open("pgx", admin)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err, "create test database")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := conn.ExecContext(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = conn.Close()
		require.NoError(t, err, "drop test database")
	})

	u, err := url.Parse(admin)
	require.NoError(t, err)
	u.Path = "/" + name
	return u.String()
}

// OpenURL opens a database URL through the same parse and constructors the server uses.
func OpenURL(t testing.TB, databaseURL string, s Settings) *database.DB {
	t.Helper()
	s = s.withDefaults()
	target, err := config.ParseDatabaseURL(databaseURL)
	require.NoError(t, err)
	var db *database.DB
	if target.Kind == config.KindSQLite {
		db, err = database.NewSQLite(target.Path, s.Timeout, s.MaxConnections, Logger())
	} else {
		db, err = database.NewPostgres(target.URL, s.Timeout, s.MaxConnections, Logger())
	}
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func NewDB(t testing.TB) *database.DB {
	t.Helper()
	return NewDBWith(t, Settings{})
}

func NewDBWith(t testing.TB, s Settings) *database.DB {
	t.Helper()
	return OpenURL(t, NewDatabaseURL(t), s)
}

func NewMigratedDB(t testing.TB) *database.DB {
	t.Helper()
	return NewMigratedDBWith(t, Settings{})
}

func NewMigratedDBWith(t testing.TB, s Settings) *database.DB {
	t.Helper()
	db := NewDBWith(t, s)
	require.NoError(t, db.Migrate(context.Background(), Logger()))
	return db
}

// Arms holds the two halves of a test that differs by database.
type Arms struct {
	Postgres func(t testing.TB)
	SQLite   func(t testing.TB)
}

// OnDialect runs the arm for db's database and fails the test if either arm is missing.
func OnDialect(t testing.TB, db *database.DB, arms Arms) {
	t.Helper()
	require.NotNil(t, arms.Postgres, "OnDialect needs a Postgres arm")
	require.NotNil(t, arms.SQLite, "OnDialect needs a SQLite arm")
	switch db.Dialect() {
	case database.Postgres:
		arms.Postgres(t)
	case database.SQLite:
		arms.SQLite(t)
	default:
		require.Failf(t, "unknown database", "%q", db.Dialect())
	}
}

func HangingListener(t testing.TB) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		var conns []net.Conn
		defer func() {
			for _, c := range conns {
				_ = c.Close()
			}
		}()
		go func() {
			<-done
			_ = ln.Close()
		}()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns = append(conns, c)
		}
	}()
	t.Cleanup(func() { close(done) })
	return ln.Addr().String()
}

type Forwarder struct {
	Addr string

	mu      sync.Mutex
	hold    chan struct{}
	held    atomic.Int64
	closed  chan struct{}
	ln      net.Listener
	conns   []net.Conn
	upgrade sync.Once
}

func NewForwarder(t testing.TB, upstream string) *Forwarder {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	f := &Forwarder{Addr: ln.Addr().String(), ln: ln, closed: make(chan struct{})}
	go f.accept(upstream)
	t.Cleanup(f.close)
	return f
}

func (f *Forwarder) Stall() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hold == nil {
		f.hold = make(chan struct{})
	}
}

func (f *Forwarder) Held() int { return int(f.held.Load()) }

func (f *Forwarder) gate() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hold
}

func (f *Forwarder) close() {
	f.upgrade.Do(func() {
		close(f.closed)
		_ = f.ln.Close()
		f.mu.Lock()
		for _, c := range f.conns {
			_ = c.Close()
		}
		f.mu.Unlock()
	})
}

func (f *Forwarder) accept(upstream string) {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		u, err := net.Dial("tcp", upstream)
		if err != nil {
			_ = c.Close()
			continue
		}
		f.mu.Lock()
		f.conns = append(f.conns, c, u)
		f.mu.Unlock()
		go f.pipe(c, u)
		go f.pipe(u, c)
	}
}

func (f *Forwarder) pipe(from, to net.Conn) {
	buf := make([]byte, 32*1024)
	for {
		n, err := from.Read(buf)
		if n > 0 {
			if hold := f.gate(); hold != nil {
				f.held.Add(1)
				select {
				case <-hold:
				case <-f.closed:
					return
				}
			}
			if _, werr := to.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			_ = to.Close()
			return
		}
	}
}

// PostgresConnections counts the connections to the test database in databaseURL
// from a separate admin connection, not counting that one.
func PostgresConnections(t testing.TB, databaseURL string) int {
	t.Helper()
	admin := os.Getenv(EnvDatabaseURL)
	require.NotEmpty(t, admin, "%s must be set; run the tests with task test", EnvDatabaseURL)
	u, err := url.Parse(databaseURL)
	require.NoError(t, err)
	conn, err := sql.Open("pgx", admin)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	var n int
	require.NoError(t, conn.QueryRow("SELECT count(*) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()", strings.TrimPrefix(u.Path, "/")).Scan(&n))
	return n
}
