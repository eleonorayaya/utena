package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/glebarez/sqlite"
	_ "github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type Dialect string

const (
	Postgres Dialect = "postgres"
	SQLite   Dialect = "sqlite"
)

type DB struct {
	gorm    *gorm.DB
	sql     *sql.DB
	timeout time.Duration
	dialect Dialect
}

func NewPostgres(url string, timeout time.Duration, maxConnections int, queryLogger *slog.Logger) (*DB, error) {
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return open(postgres.New(postgres.Config{Conn: sqlDB}), sqlDB, Postgres, timeout, maxConnections, queryLogger, nil)
}

// NewSQLite opens the file at path, an absolute path. The pragmas run in this
// order on every new connection: busy_timeout first, so the switch to WAL on a
// fresh file waits no longer than timeout. _time_format is never set, because the
// driver then ignores _txlock.
func NewSQLite(path string, timeout time.Duration, maxConnections int, queryLogger *slog.Logger) (*DB, error) {
	query := url.Values{}
	query.Add("_pragma", "busy_timeout("+strconv.FormatInt(timeout.Milliseconds(), 10)+")")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "synchronous(NORMAL)")
	query.Add("_txlock", "immediate")
	u := url.URL{Scheme: "file", Path: path, RawQuery: query.Encode()}
	sqlDB, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return open(sqlite.Dialector{Conn: sqlDB}, sqlDB, SQLite, timeout, maxConnections, queryLogger, func() time.Time { return time.Now().UTC() })
}

func open(dialector gorm.Dialector, sqlDB *sql.DB, dialect Dialect, timeout time.Duration, maxConnections int, queryLogger *slog.Logger, now func() time.Time) (*DB, error) {
	sqlDB.SetMaxOpenConns(maxConnections)
	sqlDB.SetMaxIdleConns(maxConnections)
	g, err := gorm.Open(dialector, &gorm.Config{
		DisableAutomaticPing: true,
		TranslateError:       true,
		Logger:               newLogger(queryLogger),
		NowFunc:              now,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	return &DB{gorm: g, sql: sqlDB, timeout: timeout, dialect: dialect}, nil
}

func (d *DB) Gorm() *gorm.DB { return d.gorm }

func (d *DB) Dialect() Dialect { return d.dialect }

// Stats reports the connection pool, for tests of the cap.
func (d *DB) Stats() sql.DBStats { return d.sql.Stats() }

func (d *DB) Context(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d.timeout)
}

func (d *DB) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	if err := d.gorm.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

func (d *DB) Close() error { return d.sql.Close() }
