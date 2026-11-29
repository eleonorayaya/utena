package config

import (
	"errors"
	"io/fs"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fakeEnv(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func fakeFiles(files map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		data, ok := files[path]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(data), nil
	}
}

const defaultFile = "/home/u/.config/utena/utenad.json"

func TestLoad_Precedence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		args  []string
		env   map[string]string
		files map[string]string
		want  string
	}{
		{
			name: "default under HOME",
			env:  map[string]string{"HOME": "/home/u"},
			want: "/home/u/.local/share/utena",
		},
		{
			name:  "missing default file is fine",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{},
			want:  "/home/u/.local/share/utena",
		},
		{
			name: "default under XDG_DATA_HOME",
			env:  map[string]string{"HOME": "/home/u", "XDG_DATA_HOME": "/xdg/data"},
			want: "/xdg/data/utena",
		},
		{
			name:  "file overrides default",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"data_dir": "/from/file"}`},
			want:  "/from/file",
		},
		{
			name:  "file under XDG_CONFIG_HOME",
			env:   map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/xdg/config"},
			files: map[string]string{"/xdg/config/utena/utenad.json": `{"data_dir": "/from/xdg"}`, defaultFile: `{"data_dir": "/from/home"}`},
			want:  "/from/xdg",
		},
		{
			name:  "env overrides file",
			env:   map[string]string{"HOME": "/home/u", "UTENA_DATA_DIR": "/from/env"},
			files: map[string]string{defaultFile: `{"data_dir": "/from/file"}`},
			want:  "/from/env",
		},
		{
			name:  "flag overrides env",
			args:  []string{"--data-dir", "/from/flag"},
			env:   map[string]string{"HOME": "/home/u", "UTENA_DATA_DIR": "/from/env"},
			files: map[string]string{defaultFile: `{"data_dir": "/from/file"}`},
			want:  "/from/flag",
		},
		{
			name:  "UTENA_CONFIG names the file",
			env:   map[string]string{"HOME": "/home/u", "UTENA_CONFIG": "/etc/utena.json"},
			files: map[string]string{"/etc/utena.json": `{"data_dir": "/from/utena-config"}`, defaultFile: `{"data_dir": "/from/default"}`},
			want:  "/from/utena-config",
		},
		{
			name:  "config flag overrides UTENA_CONFIG",
			args:  []string{"--config=/flag.json"},
			env:   map[string]string{"HOME": "/home/u", "UTENA_CONFIG": "/etc/utena.json"},
			files: map[string]string{"/flag.json": `{"data_dir": "/from/flag-file"}`, "/etc/utena.json": `{"data_dir": "/from/env-file"}`},
			want:  "/from/flag-file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(tt.args, fakeEnv(tt.env), fakeFiles(tt.files))
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.DataDir)
		})
	}
}

func TestLoad_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		args  []string
		env   map[string]string
		files map[string]string
		want  string
	}{
		{
			name: "missing file from flag",
			args: []string{"--config", "/missing.json"},
			env:  map[string]string{"HOME": "/home/u"},
			want: "config file /missing.json from --config: file does not exist",
		},
		{
			name: "missing file from env",
			env:  map[string]string{"HOME": "/home/u", "UTENA_CONFIG": "/missing.json"},
			want: "config file /missing.json from UTENA_CONFIG: file does not exist",
		},
		{
			name:  "unknown key",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"bogus": 1}`},
			want:  "config file " + defaultFile + `: json: unknown field "bogus"`,
		},
		{
			name:  "invalid json",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"data_dir": `},
			want:  "config file " + defaultFile + ": unexpected EOF",
		},
		{
			name:  "trailing data",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"data_dir": "/a"} {}`},
			want:  "config file " + defaultFile + ": trailing data after the config object",
		},
		{
			name: "unknown flag",
			args: []string{"--bogus"},
			env:  map[string]string{"HOME": "/home/u"},
			want: "parse flags: flag provided but not defined: -bogus",
		},
		{
			name: "unexpected argument",
			args: []string{"serve"},
			env:  map[string]string{"HOME": "/home/u"},
			want: `unexpected argument: "serve"`,
		},
		{
			name:  "wrong type in file",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"data_dir": 3}`},
			want:  "data_dir from " + defaultFile + ": wrong type: want string, got number",
		},
		{
			name: "relative data dir from flag",
			args: []string{"--data-dir", "relative"},
			env:  map[string]string{"HOME": "/home/u"},
			want: "data_dir from --data-dir: must be an absolute path",
		},
		{
			name: "relative data dir from env",
			env:  map[string]string{"HOME": "/home/u", "UTENA_DATA_DIR": "relative"},
			want: "data_dir from UTENA_DATA_DIR: must be an absolute path",
		},
		{
			name:  "relative data dir from file",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"data_dir": "relative"}`},
			want:  "data_dir from " + defaultFile + ": must be an absolute path",
		},
		{
			name: "relative default without HOME",
			env:  map[string]string{},
			want: "data_dir from default: must be an absolute path",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Load(tt.args, fakeEnv(tt.env), fakeFiles(tt.files))
			assert.EqualError(t, err, tt.want)
		})
	}
}

func TestLoad_ReadError(t *testing.T) {
	t.Parallel()

	errDenied := errors.New("permission denied")
	readFile := func(string) ([]byte, error) { return nil, errDenied }

	_, err := Load(nil, fakeEnv(map[string]string{"HOME": "/home/u"}), readFile)
	require.Error(t, err)
	assert.ErrorIs(t, err, errDenied)
	assert.Equal(t, "config file "+defaultFile+": permission denied", err.Error())
}

var errPortRange = errors.New("must be between 1 and 65535")

type serverConfig struct {
	Port    int      `json:"port" env:"TEST_PORT" flag:"port"`
	Timeout Duration `json:"timeout" env:"TEST_TIMEOUT" flag:"timeout"`
	Debug   bool     `json:"debug" env:"TEST_DEBUG" flag:"debug"`
	Name    string   `json:"name" env:"TEST_NAME" flag:"name"`
}

func (c *serverConfig) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return &FieldError{Key: "port", Err: errPortRange}
	}
	return nil
}

type testConfig struct {
	DataDir string       `json:"data_dir" env:"UTENA_DATA_DIR" flag:"data-dir"`
	Server  serverConfig `json:"server"`
}

func defaultTestConfig() testConfig {
	return testConfig{DataDir: "/data", Server: serverConfig{Port: 8080, Timeout: Duration(30 * time.Second), Name: "utena"}}
}

const serverFile = `{"server": {"port": 9000, "timeout": "1m", "debug": true, "name": "file"}}`

func TestLoadInto_NestedPrecedence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		args  []string
		env   map[string]string
		files map[string]string
		want  serverConfig
	}{
		{
			name: "defaults",
			want: serverConfig{Port: 8080, Timeout: Duration(30 * time.Second), Name: "utena"},
		},
		{
			name:  "file overrides defaults",
			files: map[string]string{defaultFile: serverFile},
			want:  serverConfig{Port: 9000, Timeout: Duration(time.Minute), Debug: true, Name: "file"},
		},
		{
			name:  "env overrides file",
			env:   map[string]string{"TEST_PORT": "9100", "TEST_TIMEOUT": "2m", "TEST_DEBUG": "false", "TEST_NAME": "env"},
			files: map[string]string{defaultFile: serverFile},
			want:  serverConfig{Port: 9100, Timeout: Duration(2 * time.Minute), Name: "env"},
		},
		{
			name:  "empty known table is fine",
			files: map[string]string{defaultFile: `{"server": {}}`},
			want:  serverConfig{Port: 8080, Timeout: Duration(30 * time.Second), Name: "utena"},
		},
		{
			name: "flags override env",
			args: []string{"--port", "9200", "--timeout=3m", "--debug", "--name", "flag"},
			env:  map[string]string{"TEST_PORT": "9100", "TEST_TIMEOUT": "2m", "TEST_DEBUG": "false", "TEST_NAME": "env"},
			want: serverConfig{Port: 9200, Timeout: Duration(3 * time.Minute), Debug: true, Name: "flag"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := map[string]string{"HOME": "/home/u"}
			maps.Copy(env, tt.env)
			cfg := defaultTestConfig()
			require.NoError(t, LoadInto(&cfg, tt.args, fakeEnv(env), fakeFiles(tt.files)))
			assert.Equal(t, tt.want, cfg.Server)
			assert.Equal(t, "/data", cfg.DataDir)
		})
	}
}

func TestLoadInto_NestedErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		args  []string
		env   map[string]string
		files map[string]string
		want  string
	}{
		{
			name: "bad duration from flag",
			args: []string{"--timeout", "soon"},
			want: `server.timeout from --timeout: parse duration: time: invalid duration "soon"`,
		},
		{
			name: "bad duration from env",
			env:  map[string]string{"TEST_TIMEOUT": "soon"},
			want: `server.timeout from TEST_TIMEOUT: parse duration: time: invalid duration "soon"`,
		},
		{
			name:  "bad duration from file",
			files: map[string]string{defaultFile: `{"server": {"timeout": "soon"}}`},
			want:  "config file " + defaultFile + `: parse duration: time: invalid duration "soon"`,
		},
		{
			name: "bad integer from env",
			env:  map[string]string{"TEST_PORT": "many"},
			want: `server.port from TEST_PORT: parse integer: strconv.Atoi: parsing "many": invalid syntax`,
		},
		{
			name:  "unknown nested key",
			files: map[string]string{defaultFile: `{"server": {"host": "x"}}`},
			want:  "config file " + defaultFile + `: json: unknown field "host"`,
		},
		{
			name:  "plain value for a known table",
			files: map[string]string{defaultFile: `{"server": 3}`},
			want:  "server from " + defaultFile + ": wrong type: want config.serverConfig, got number",
		},
		{
			name:  "duration number in file",
			files: map[string]string{defaultFile: `{"server": {"timeout": 30}}`},
			want:  "server.timeout from " + defaultFile + ": wrong type: want config.Duration, got number",
		},
		{
			name: "failed nested Validate",
			env:  map[string]string{"TEST_PORT": "0"},
			want: "server.port from TEST_PORT: must be between 1 and 65535",
		},
		{
			name:  "failed nested Validate from file",
			files: map[string]string{defaultFile: `{"server": {"port": 70000}}`},
			want:  "server.port from " + defaultFile + ": must be between 1 and 65535",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := map[string]string{"HOME": "/home/u"}
			maps.Copy(env, tt.env)
			cfg := defaultTestConfig()
			err := LoadInto(&cfg, tt.args, fakeEnv(env), fakeFiles(tt.files))
			assert.EqualError(t, err, tt.want)
		})
	}
}
