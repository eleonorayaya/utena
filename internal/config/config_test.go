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
