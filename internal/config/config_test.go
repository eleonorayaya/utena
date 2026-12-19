package config_test

import (
	"os"
	"path/filepath"
	"strings"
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
		{"sqlite", "UTENA_SQLITE", "sqlite", [4]string{"/a/one.db", "/a/two.db", "/a/three.db", ""}, func(s config.Server) string { return s.SQLite }, ""},
		{"shutdown_timeout", "UTENA_SHUTDOWN_TIMEOUT", "shutdown-timeout", [4]string{"1s", "2s", "3s", ""}, func(s config.Server) string { return s.ShutdownTimeout }, "10s"},
		{"permissions", "UTENA_PERMISSIONS", "permissions", [4]string{"log", "enforce", "log", ""}, func(s config.Server) string { return s.Permissions }, "enforce"},
		{"agent_tokens", "UTENA_AGENT_TOKENS", "agent-tokens", [4]string{"enforce", "log", "enforce", ""}, func(s config.Server) string { return s.AgentTokens }, "log"},
		{"identity_key", "UTENA_IDENTITY_KEY", "identity-key", [4]string{strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32), ""}, func(s config.Server) string { return s.IdentityKey }, ""},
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
		{"relative sqlite path", func(s *config.Server) { s.DatabaseURL, s.SQLite = "", "record.db" }, "server.sqlite"},
		{"sqlite in memory", func(s *config.Server) { s.DatabaseURL, s.SQLite = "", ":memory:" }, "server.sqlite"},
		{"sqlite with no file", func(s *config.Server) { s.DatabaseURL, s.SQLite = "", "/tmp/" }, "server.sqlite"},
		{"zero duration", func(s *config.Server) { s.ShutdownTimeout = "0s" }, "server.shutdown_timeout"},
		{"negative duration", func(s *config.Server) { s.ShutdownTimeout = "-1s" }, "server.shutdown_timeout"},
		{"bad permissions", func(s *config.Server) { s.Permissions = "bogus" }, "server.permissions"},
		{"empty permissions", func(s *config.Server) { s.Permissions = "" }, "server.permissions"},
		{"bad agent tokens", func(s *config.Server) { s.AgentTokens = "bogus" }, "server.agent_tokens"},
		{"empty agent tokens", func(s *config.Server) { s.AgentTokens = "" }, "server.agent_tokens"},
		{"short identity key", func(s *config.Server) { s.IdentityKey = "short" }, "server.identity_key"},
		{"enforce without an identity key", func(s *config.Server) { s.AgentTokens = "enforce" }, "server.identity_key"},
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

func TestServer_SQLiteIsNotSetByAnEmptyEnvironmentValueAndIsAFileKey(t *testing.T) {
	t.Parallel()
	var c config.Config
	c.Server.Defaults()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"sqlite":"/a/file.db"}}`), 0o600))
	_, err := config.Load(path, &c)
	require.NoError(t, err)
	assert.Equal(t, "/a/file.db", c.Server.SQLite)

	c.Server.ApplyEnv(func(name string) (string, bool) { return "", name == "UTENA_SQLITE" })
	assert.Equal(t, "", c.Server.SQLite, "an empty value is not set")
	c.Server.DatabaseURL = "postgres://x"
	assert.NoError(t, c.Server.Validate(), "an empty sqlite does not conflict with database_url")
}

func TestServer_ValidateTheDatabaseChoice(t *testing.T) {
	t.Parallel()
	const both = "server.sqlite and server.database_url are both set; set only one (file key server.sqlite, environment UTENA_SQLITE, flag --sqlite)"

	tests := []struct {
		name      string
		url, path string
		want      []string
		notWant   []string
	}{
		{"sqlite alone", "", "/var/lib/utena/record.db", nil, nil},
		{"postgres alone", "postgres://x", "", nil, nil},
		{"both", "postgres://x", "/var/lib/utena/record.db", []string{both}, nil},
		{"neither", "", "", []string{"server.database_url is required"}, []string{"server.sqlite"}},
		{"both with a bad path is the conflict", "postgres://x", "record.db", []string{both}, []string{"absolute"}},
		{"a sqlite: url is a postgres value", "sqlite:", "", nil, nil},
		{"a sqlite:/// url is a postgres value", "sqlite:///x", "", nil, nil},
		{"relative", "", "record.db", []string{"server.sqlite", "absolute"}, []string{both}},
		{"dot relative", "", "./record.db", []string{"server.sqlite", "absolute"}, []string{both}},
		{"memory", "", ":memory:", []string{"server.sqlite", ":memory:"}, []string{both}},
		{"memory in a directory", "", "/tmp/:memory:", []string{"server.sqlite", ":memory:"}, []string{both}},
		{"memory at the root", "", "/:memory:", []string{"server.sqlite", ":memory:"}, []string{both}},
		{"directory", "", "/tmp/", []string{"server.sqlite", "directory"}, []string{both}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var s config.Server
			s.Defaults()
			s.DatabaseURL, s.SQLite = tt.url, tt.path
			err := s.Validate()
			if tt.want == nil {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			for _, w := range tt.want {
				assert.Contains(t, err.Error(), w)
			}
			for _, w := range tt.notWant {
				assert.NotContains(t, err.Error(), w)
			}
		})
	}
}

func TestServer_BothDatabasesAreJudgedAfterLayering(t *testing.T) {
	t.Parallel()
	var c config.Config
	c.Server.Defaults()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"database_url":"postgres://file"}}`), 0o600))
	_, err := config.Load(path, &c)
	require.NoError(t, err)
	c.Server.ApplyEnv(func(name string) (string, bool) { return "/a/env.db", name == "UTENA_SQLITE" })
	err = c.Server.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "server.database_url")
	assert.Contains(t, err.Error(), "server.sqlite")

	var d config.Config
	d.Server.Defaults()
	d.Server.ApplyEnv(func(name string) (string, bool) { return "postgres://env", name == "UTENA_DATABASE_URL" })
	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	d.Server.RegisterFlags(fs)
	require.NoError(t, fs.Parse([]string{"--sqlite=/a/flag.db"}))
	d.Server.ApplyFlags(fs)
	err = d.Server.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "server.database_url")
	assert.Contains(t, err.Error(), "server.sqlite")
}
