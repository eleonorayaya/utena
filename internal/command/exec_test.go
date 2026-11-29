package command

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExec_Run(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("in dir"), 0o600))

	tests := []struct {
		name       string
		cmd        Cmd
		wantStdout string
		wantStderr string
	}{
		{
			name:       "stdout and stderr",
			cmd:        Cmd{Name: "sh", Args: []string{"-c", "echo out; echo err >&2"}},
			wantStdout: "out\n",
			wantStderr: "err\n",
		},
		{
			name:       "args are not run through a shell",
			cmd:        Cmd{Name: "echo", Args: []string{"$HOME", "a;b"}},
			wantStdout: "$HOME a;b\n",
		},
		{
			name:       "env adds to the environment",
			cmd:        Cmd{Name: "sh", Args: []string{"-c", "echo $UTENA_TEST_VAR; test -n \"$PATH\" && echo path"}, Env: []string{"UTENA_TEST_VAR=hello"}},
			wantStdout: "hello\npath\n",
		},
		{
			name:       "dir",
			cmd:        Cmd{Name: "cat", Args: []string{"marker.txt"}, Dir: dir},
			wantStdout: "in dir",
		},
		{
			name:       "stdin",
			cmd:        Cmd{Name: "cat", Stdin: []byte("from stdin")},
			wantStdout: "from stdin",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result, err := NewExec().Run(t.Context(), tt.cmd)

			require.NoError(t, err)
			assert.Equal(t, tt.wantStdout, string(result.Stdout))
			assert.Equal(t, tt.wantStderr, string(result.Stderr))
			assert.Equal(t, 0, result.ExitCode)
		})
	}
}

func TestExec_NonZeroExit(t *testing.T) {
	t.Parallel()

	result, err := NewExec().Run(t.Context(), Cmd{Name: "sh", Args: []string{"-c", "echo partial; echo '  bad thing  ' >&2; exit 3"}})

	require.Error(t, err)
	assert.Equal(t, "sh: exit status 3: bad thing", err.Error())
	var exitErr *ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.ExitCode)
	assert.Equal(t, "bad thing", exitErr.Stderr)
	assert.Equal(t, "partial\n", string(result.Stdout))
	assert.Equal(t, 3, result.ExitCode)
}

func TestExec_MissingCommand(t *testing.T) {
	t.Parallel()

	_, err := NewExec().Run(t.Context(), Cmd{Name: "utena-no-such-command"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "utena-no-such-command")
	var exitErr *ExitError
	assert.False(t, errors.As(err, &exitErr))
}

func TestExec_CancelledContext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     func(t *testing.T) context.Context
		wantErr error
	}{
		{
			name: "cancelled",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
		{
			name: "timed out",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
				t.Cleanup(cancel)
				return ctx
			},
			wantErr: context.DeadlineExceeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			start := time.Now()
			_, err := NewExec().Run(tt.ctx(t), Cmd{Name: "sh", Args: []string{"-c", "sleep 30; echo done"}})

			require.ErrorIs(t, err, tt.wantErr)
			assert.Less(t, time.Since(start), 10*time.Second)
		})
	}
}
