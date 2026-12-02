package config

import (
	"errors"
	"net/url"
	"path"
	"strings"
)

type DatabaseKind int

const (
	KindPostgres DatabaseKind = iota + 1
	KindSQLite
)

// MinDatabaseConnections is the smallest allowed cap on open database
// connections. One would make a code path that queries outside its own open
// transaction wait for itself.
const MinDatabaseConnections = 2

const sqliteScheme = "sqlite:"

// DatabaseURL is a parsed server.database_url. For Postgres, URL is the value as
// given. For SQLite, Path is the absolute file path, or empty for the bare
// "sqlite:", which the caller resolves to the default file.
type DatabaseURL struct {
	Kind DatabaseKind
	URL  string
	Path string
}

// ParseDatabaseURL decides the database by the start of the value: "sqlite:" is
// SQLite and every other value is Postgres, passed on unchanged. It checks syntax
// only; it looks nothing up in the environment.
func ParseDatabaseURL(value string) (DatabaseURL, error) {
	if !strings.HasPrefix(value, sqliteScheme) {
		return DatabaseURL{Kind: KindPostgres, URL: value}, nil
	}
	const form = "must be sqlite: or sqlite:///ABSOLUTE/PATH"
	if value == sqliteScheme {
		return DatabaseURL{Kind: KindSQLite}, nil
	}
	if strings.ContainsAny(value, "?#") {
		return DatabaseURL{}, errors.New(form + ", with no query string or fragment")
	}
	u, err := url.Parse(value)
	if err != nil || u.Opaque != "" || u.Host != "" || !strings.HasPrefix(value, "sqlite:///") {
		return DatabaseURL{}, errors.New(form)
	}
	if !path.IsAbs(u.Path) || strings.Contains(u.Path, ":memory:") || strings.HasSuffix(u.Path, "/") {
		return DatabaseURL{}, errors.New(form + ", naming a file on disk")
	}
	return DatabaseURL{Kind: KindSQLite, Path: u.Path}, nil
}
