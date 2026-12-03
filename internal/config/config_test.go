package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

type layers struct {
	file string
	env  string
	flag string
}

func resolve(t *testing.T, key, envName, flag string, l layers) config.Server {
	t.Helper()
	var c config.Config
	c.Server.Defaults()
	if l.file != "" {
		path := filepath.Join(t.TempDir(), "config.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"server":{"`+key+`":"`+l.file+`"}}`), 0o600))
		_, err := config.Load(path, &c)
		require.NoError(t, err)
	}
	c.Server.ApplyEnv(func(name string) (string, bool) { return l.env, name == envName && l.env != "" })
	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	c.Server.RegisterFlags(fs)
	args := []string{}
	if l.flag != "" {
		args = append(args, "--"+flag+"="+l.flag)
	}
	require.NoError(t, fs.Parse(args))
	c.Server.ApplyFlags(fs)
	return c.Server
}

func TestServer_EachLayerWinsOverTheOneBefore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		key, env, flag string
		values         [4]string
		get            func(config.Server) string
		def            string
	}{
		{"listen", "UTENA_LISTEN", "listen", [4]string{"127.0.0.1:1", "127.0.0.1:2", "127.0.0.1:3", ""}, func(s config.Server) string { return s.Listen }, "127.0.0.1:8484"},
		{"log_level", "UTENA_LOG_LEVEL", "log-level", [4]string{"debug", "warn", "error", ""}, func(s config.Server) string { return s.LogLevel }, "info"},
		{"database_log_level", "UTENA_DATABASE_LOG_LEVEL", "database-log-level", [4]string{"debug", "info", "error", ""}, func(s config.Server) string { return s.DatabaseLogLevel }, "warn"},
		{"database_timeout", "UTENA_DATABASE_TIMEOUT", "database-timeout", [4]string{"1s", "2s", "3s", ""}, func(s config.Server) string { return s.DatabaseTimeout }, "5s"},
		{"database_max_connections", "UTENA_DATABASE_MAX_CONNECTIONS", "database-max-connections", [4]string{"2", "3", "5", ""}, func(s config.Server) string { return s.DatabaseMaxConnections }, "4"},
		{"shutdown_timeout", "UTENA_SHUTDOWN_TIMEOUT", "shutdown-timeout", [4]string{"1s", "2s", "3s", ""}, func(s config.Server) string { return s.ShutdownTimeout }, "10s"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			t.Parallel()
			f, e, g := tt.values[0], tt.values[1], tt.values[2]
			assert.Equal(t, tt.def, tt.get(resolve(t, tt.key, tt.env, tt.flag, layers{})), "default")
			assert.Equal(t, f, tt.get(resolve(t, tt.key, tt.env, tt.flag, layers{file: f})), "file over default")
			assert.Equal(t, e, tt.get(resolve(t, tt.key, tt.env, tt.flag, layers{file: f, env: e})), "env over file")
			assert.Equal(t, g, tt.get(resolve(t, tt.key, tt.env, tt.flag, layers{file: f, env: e, flag: g})), "flag over env")
		})
	}
}

func TestServer_DatabaseURLComesFromTheFileOrTheEnvironmentAndHasNoFlag(t *testing.T) {
	t.Parallel()
	var c config.Config
	c.Server.Defaults()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"database_url":"postgres://file"}}`), 0o600))
	_, err := config.Load(path, &c)
	require.NoError(t, err)
	assert.Equal(t, "postgres://file", c.Server.DatabaseURL)

	c.Server.ApplyEnv(func(name string) (string, bool) { return "postgres://env", name == "UTENA_DATABASE_URL" })
	assert.Equal(t, "postgres://env", c.Server.DatabaseURL)

	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	c.Server.RegisterFlags(fs)
	assert.Nil(t, fs.Lookup("database-url"))
	assert.Error(t, fs.Parse([]string{"--database-url=postgres://flag"}))
}

func TestServer_ValidateNamesTheBadSetting(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*config.Server)
		want   string
	}{
		{"missing url", func(s *config.Server) { s.DatabaseURL = "" }, "server.database_url"},
		{"bad listen", func(s *config.Server) { s.Listen = "nope" }, "server.listen"},
		{"bad level", func(s *config.Server) { s.LogLevel = "loud" }, "server.log_level"},
		{"bad database level", func(s *config.Server) { s.DatabaseLogLevel = "" }, "server.database_log_level"},
		{"bad duration", func(s *config.Server) { s.DatabaseTimeout = "soon" }, "server.database_timeout"},
		{"one connection", func(s *config.Server) { s.DatabaseMaxConnections = "1" }, "server.database_max_connections"},
		{"zero connections", func(s *config.Server) { s.DatabaseMaxConnections = "0" }, "server.database_max_connections"},
		{"negative connections", func(s *config.Server) { s.DatabaseMaxConnections = "-3" }, "server.database_max_connections"},
		{"connections not a number", func(s *config.Server) { s.DatabaseMaxConnections = "abc" }, "server.database_max_connections"},
		{"empty connections", func(s *config.Server) { s.DatabaseMaxConnections = "" }, "server.database_max_connections"},
		{"relative sqlite path", func(s *config.Server) { s.DatabaseURL = "sqlite:record.db" }, "server.database_url"},
		{"sqlite with a host", func(s *config.Server) { s.DatabaseURL = "sqlite://host/record.db" }, "server.database_url"},
		{"sqlite with a query", func(s *config.Server) { s.DatabaseURL = "sqlite:///tmp/record.db?mode=ro" }, "server.database_url"},
		{"sqlite with a fragment", func(s *config.Server) { s.DatabaseURL = "sqlite:///tmp/record.db#x" }, "server.database_url"},
		{"sqlite in memory", func(s *config.Server) { s.DatabaseURL = "sqlite::memory:" }, "server.database_url"},
		{"sqlite in memory with a path", func(s *config.Server) { s.DatabaseURL = "sqlite:///:memory:" }, "server.database_url"},
		{"sqlite memory mode", func(s *config.Server) { s.DatabaseURL = "sqlite:///tmp/x.db?mode=memory" }, "server.database_url"},
		{"sqlite with no file", func(s *config.Server) { s.DatabaseURL = "sqlite:///tmp/" }, "server.database_url"},
		{"zero duration", func(s *config.Server) { s.ShutdownTimeout = "0s" }, "server.shutdown_timeout"},
		{"negative duration", func(s *config.Server) { s.ShutdownTimeout = "-1s" }, "server.shutdown_timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var s config.Server
			s.Defaults()
			s.DatabaseURL = "postgres://x"
			require.NoError(t, s.Validate())
			tt.mutate(&s)
			err := s.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestLoad_RejectsUnknownKeysAndTrailingData(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"unknown top":    `{"nope":1}`,
		"unknown nested": `{"server":{"nope":1}}`,
		"invalid json":   `{`,
		"trailing":       `{} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "c.json")
			require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
			_, err := config.Load(path, &config.Config{})
			assert.Error(t, err)
		})
	}
}

func TestPath_PrefersTheEnvironment(t *testing.T) {
	t.Parallel()

	got, err := config.Path(func(string) (string, bool) { return "/x/c.json", true }, func() (string, error) { return "/home/c", nil })
	require.NoError(t, err)
	assert.Equal(t, "/x/c.json", got)

	got, err = config.Path(func(string) (string, bool) { return "", false }, func() (string, error) { return "/home/c", nil })
	require.NoError(t, err)
	assert.Equal(t, "/home/c/utena/config.json", got)
}

func TestServer_MaxConnectionsDefaultsToFourAndIsAStringInTheFile(t *testing.T) {
	t.Parallel()
	var c config.Config
	c.Server.Defaults()
	assert.Equal(t, 4, c.Server.DatabaseMaxConnectionsValue())

	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"database_max_connections":"7"}}`), 0o600))
	_, err := config.Load(path, &c)
	require.NoError(t, err)
	assert.Equal(t, 7, c.Server.DatabaseMaxConnectionsValue())

	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"database_max_connections":7}}`), 0o600))
	_, err = config.Load(path, &config.Config{})
	assert.Error(t, err, "a JSON number is a decode error")
}

func TestParseDatabaseURL_SqliteFormsAndEverythingElseIsPostgres(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]config.DatabaseURL{
		"postgres://u:p@h/d":          {Kind: config.KindPostgres, URL: "postgres://u:p@h/d"},
		"host=h dbname=d":             {Kind: config.KindPostgres, URL: "host=h dbname=d"},
		"SQLITE:///x":                 {Kind: config.KindPostgres, URL: "SQLITE:///x"},
		"sqlite:":                     {Kind: config.KindSQLite},
		"sqlite:///var/lib/record.db": {Kind: config.KindSQLite, Path: "/var/lib/record.db"},
		"sqlite:///a%20b/c.db":        {Kind: config.KindSQLite, Path: "/a b/c.db"},
	} {
		got, err := config.ParseDatabaseURL(value)
		require.NoError(t, err, value)
		assert.Equal(t, want, got, value)
	}
}
