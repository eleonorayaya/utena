package config

import (
	"encoding/json"
	"errors"
	"io/fs"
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

const defaultFile = "/home/u/.config/utena-next/config.json"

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
			want: "/home/u/utena-next-sessions",
		},
		{
			name:  "missing default file is fine",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{},
			want:  "/home/u/utena-next-sessions",
		},
		{
			name:  "file overrides default",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"host": {"root": "/from/file"}}`},
			want:  "/from/file",
		},
		{
			name:  "file under XDG_CONFIG_HOME",
			env:   map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/xdg/config"},
			files: map[string]string{"/xdg/config/utena-next/config.json": `{"host": {"root": "/from/xdg"}}`, defaultFile: `{"host": {"root": "/from/home"}}`},
			want:  "/from/xdg",
		},
		{
			name:  "env overrides file",
			env:   map[string]string{"HOME": "/home/u", "UTENA_HOST_ROOT": "/from/env"},
			files: map[string]string{defaultFile: `{"host": {"root": "/from/file"}}`},
			want:  "/from/env",
		},
		{
			name:  "flag overrides env",
			args:  []string{"--host-root", "/from/flag"},
			env:   map[string]string{"HOME": "/home/u", "UTENA_HOST_ROOT": "/from/env"},
			files: map[string]string{defaultFile: `{"host": {"root": "/from/file"}}`},
			want:  "/from/flag",
		},
		{
			name:  "UTENA_CONFIG names the file",
			env:   map[string]string{"HOME": "/home/u", "UTENA_CONFIG": "/etc/utena.json"},
			files: map[string]string{"/etc/utena.json": `{"host": {"root": "/from/utena-config"}}`, defaultFile: `{"host": {"root": "/from/default"}}`},
			want:  "/from/utena-config",
		},
		{
			name:  "config flag overrides UTENA_CONFIG",
			args:  []string{"--config=/flag.json"},
			env:   map[string]string{"HOME": "/home/u", "UTENA_CONFIG": "/etc/utena.json"},
			files: map[string]string{"/flag.json": `{"host": {"root": "/from/flag-file"}}`, "/etc/utena.json": `{"host": {"root": "/from/env-file"}}`},
			want:  "/from/flag-file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(tt.args, fakeEnv(tt.env), fakeFiles(tt.files))
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.Host.Root)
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
			name:  "wrong type in file",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"host": {"root": 3}}`},
			want:  "host.root from " + defaultFile + ": wrong type: want string, got number",
		},
		{
			name:  "invalid json",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"host": {"root": `},
			want:  "config file " + defaultFile + ": unexpected EOF",
		},
		{
			name:  "trailing data",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"host": {"root": "/a"}} {}`},
			want:  "config file " + defaultFile + ": trailing data after the config object",
		},
		{
			name:  "unknown nested key",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"host": {"bogus": 1}}`},
			want:  "config file " + defaultFile + `: json: unknown field "bogus"`,
		},
		{
			name:  "plain value where a section is expected",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"host": "/a"}`},
			want:  "host from " + defaultFile + ": wrong type: want config.Host, got string",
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
			name: "relative host root from flag",
			args: []string{"--host-root", "relative"},
			env:  map[string]string{"HOME": "/home/u"},
			want: "host.root: must be an absolute path",
		},
		{
			name: "relative host root from env",
			env:  map[string]string{"HOME": "/home/u", "UTENA_HOST_ROOT": "relative"},
			want: "host.root: must be an absolute path",
		},
		{
			name:  "relative host root from file",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"host": {"root": "relative"}}`},
			want:  "host.root: must be an absolute path",
		},
		{
			name: "relative default without HOME",
			env:  map[string]string{},
			want: "host.root: must be an absolute path",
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
	require.ErrorIs(t, err, errDenied)
	assert.EqualError(t, err, "config file "+defaultFile+": permission denied")
}

type durationHolder struct {
	Timeout Duration `json:"timeout"`
}

func TestDuration_UnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    Duration
		wantErr string
	}{
		{name: "seconds", input: `{"timeout": "30s"}`, want: Duration(30 * time.Second)},
		{name: "compound", input: `{"timeout": "1h2m"}`, want: Duration(time.Hour + 2*time.Minute)},
		{name: "bad string", input: `{"timeout": "soon"}`, wantErr: `parse duration: time: invalid duration "soon"`},
		{name: "number", input: `{"timeout": 30}`, wantErr: "json: cannot unmarshal number into Go struct field durationHolder.timeout of type config.Duration"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var h durationHolder
			err := json.Unmarshal([]byte(tt.input), &h)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, h.Timeout)
		})
	}
}

func TestDuration_MarshalJSON(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal(durationHolder{Timeout: Duration(90 * time.Second)})
	require.NoError(t, err)
	assert.JSONEq(t, `{"timeout": "1m30s"}`, string(data))
}
