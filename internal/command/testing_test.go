package command

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingTB struct {
	testing.TB
	errors []string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func TestFakeRunner_Matching(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	fake := NewFakeRunner(t,
		FakeRule{Name: "git", Args: []string{"status"}, Result: Result{Stdout: []byte("clean")}},
		FakeRule{Name: "git", Args: []string{"push"}, Result: Result{Stderr: []byte(" rejected \n"), ExitCode: 1}},
	)
	fake.On(FakeRule{Name: "rex", Args: []string{"whoami"}, Err: errBoom})

	tests := []struct {
		name       string
		cmd        Cmd
		wantStdout string
		wantCode   int
		wantErr    string
	}{
		{name: "output", cmd: Cmd{Name: "git", Args: []string{"status"}}, wantStdout: "clean"},
		{name: "exit code", cmd: Cmd{Name: "git", Args: []string{"push"}}, wantCode: 1, wantErr: "git: exit status 1: rejected"},
		{name: "error", cmd: Cmd{Name: "rex", Args: []string{"whoami"}}, wantErr: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result, err := fake.Run(t.Context(), tt.cmd)

			assert.Equal(t, tt.wantStdout, string(result.Stdout))
			assert.Equal(t, tt.wantCode, result.ExitCode)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestFakeRunner_ExitCodeIsExitError(t *testing.T) {
	t.Parallel()

	fake := NewFakeRunner(t, FakeRule{Name: "git", Args: []string{"fetch"}, Result: Result{ExitCode: 128}})

	_, err := fake.Run(t.Context(), Cmd{Name: "git", Args: []string{"fetch"}})

	var exitErr *ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 128, exitErr.ExitCode)
}

func TestFakeRunner_RecordsCalls(t *testing.T) {
	t.Parallel()

	fake := NewFakeRunner(t,
		FakeRule{Name: "git", Args: []string{"status"}},
		FakeRule{Name: "git", Args: []string{"log"}},
	)
	first := Cmd{Name: "git", Args: []string{"status"}, Dir: "/repo", Env: []string{"A=1"}, Stdin: []byte("in")}
	second := Cmd{Name: "git", Args: []string{"log"}}

	_, err := fake.Run(t.Context(), first)
	require.NoError(t, err)
	_, err = fake.Run(t.Context(), second)
	require.NoError(t, err)

	assert.Equal(t, []Cmd{first, second}, fake.Calls())
}

func TestFakeRunner_FailsOnUnmatchedCall(t *testing.T) {
	t.Parallel()

	tb := &recordingTB{TB: t}
	fake := NewFakeRunner(tb, FakeRule{Name: "git", Args: []string{"status"}})

	_, err := fake.Run(t.Context(), Cmd{Name: "git", Args: []string{"status", "--short"}})

	require.Error(t, err)
	assert.Equal(t, []string{"fake runner: no rule matches \"git status --short\""}, tb.errors)
	assert.Len(t, fake.Calls(), 1)
}
