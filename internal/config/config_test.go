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

const defaultFile = "/home/u/.config/utena/config.json"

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
			files: map[string]string{"/xdg/config/utena/config.json": `{"data_dir": "/from/xdg"}`, defaultFile: `{"data_dir": "/from/home"}`},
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
			name:  "wrong type in file",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"data_dir": 3}`},
			want:  "data_dir from " + defaultFile + ": wrong type: want string, got number",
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
			name: "relative data dir from flag",
			args: []string{"--data-dir", "relative"},
			env:  map[string]string{"HOME": "/home/u"},
			want: "data_dir: must be an absolute path",
		},
		{
			name: "relative data dir from env",
			env:  map[string]string{"HOME": "/home/u", "UTENA_DATA_DIR": "relative"},
			want: "data_dir: must be an absolute path",
		},
		{
			name:  "relative data dir from file",
			env:   map[string]string{"HOME": "/home/u"},
			files: map[string]string{defaultFile: `{"data_dir": "relative"}`},
			want:  "data_dir: must be an absolute path",
		},
		{
			name: "relative default without HOME",
			env:  map[string]string{},
			want: "data_dir: must be an absolute path",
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
