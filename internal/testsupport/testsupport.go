package testsupport

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/database"
)

const EnvDatabaseURL = "UTENA_NEXT_TEST_DATABASE_URL"

func Logger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func NewDatabaseURL(t testing.TB) string {
	t.Helper()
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

func NewDB(t testing.TB) *database.DB {
	t.Helper()
	db, err := database.New(NewDatabaseURL(t), 5*time.Second, Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func NewMigratedDB(t testing.TB) *database.DB {
	t.Helper()
	db := NewDB(t)
	require.NoError(t, db.Migrate(context.Background(), Logger()))
	return db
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
