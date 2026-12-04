package workspace_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

const stubPS = `#!/bin/sh
case "$*" in
*ppid*) echo " 77" ;;
*command*) echo "$PS_COMMAND" ;;
*comm*) echo "$PS_COMM" ;;
esac
`

func runPark(t *testing.T, dir string, env []string, args ...string) int {
	t.Helper()
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(filepath.Join(home, "utena", "workspaces", "demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "ps"), []byte(stubPS), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", append([]string{"-c", workspace.ParkScript, "sh", "demo", "impl"}, args...)...)
	cmd.Env = append([]string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}, env...)
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0
}

func TestParkScript_WritesTheRequestThenKillsTheProcess(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	victim := exec.Command("sleep", "30")
	if err := victim.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = victim.Process.Kill() }()
	waited := make(chan error, 1)
	go func() { waited <- victim.Wait() }()

	code := runPark(t, dir, []string{"PS_COMM=/bin/sh", "PS_COMMAND=sh -c x conv-1"}, strconv.Itoa(victim.Process.Pid), "conv-1", "--ready", "--tag", "a-b", "it's \"x\" $(y)")

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(filepath.Join(dir, "home", "utena", "workspaces", "demo", ".utena", "park", "impl"))
	assert.NoError(t, err)
	assert.Equal(t, "--ready\n--tag\na-b\nit's \"x\" $(y)\n", string(data))
	assert.Error(t, <-waited, "the process was killed")
}

func TestParkScript_RefusesAProcessThatIsNotTheWrappersChildAndWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	tests := map[string][]string{
		"the parent is not sh":     {"PS_COMM=zsh", "PS_COMMAND=sh conv-1"},
		"the conversation is gone": {"PS_COMM=sh", "PS_COMMAND=sh other"},
	}
	for name, env := range tests {
		code := runPark(t, dir, env, strconv.Itoa(os.Getpid()), "conv-1", "--ready", "go")
		assert.Equal(t, 40, code, name)
		assert.NoFileExists(t, filepath.Join(dir, "home", "utena", "workspaces", "demo", ".utena", "park", "impl"), name)
	}
	assert.Equal(t, 40, runPark(t, dir, []string{"PS_COMM=sh", "PS_COMMAND=conv-1"}, "x1", "conv-1", "go"), "a pid that is not a number")
}

func TestParkScript_AnExistingRequestExitsFortyOneAndIsKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	park := filepath.Join(dir, "home", "utena", "workspaces", "demo", ".utena", "park")
	if err := os.MkdirAll(park, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(park, "impl"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code := runPark(t, dir, []string{"PS_COMM=sh", "PS_COMMAND=conv-1"}, strconv.Itoa(os.Getpid()), "conv-1", "go")

	assert.Equal(t, 41, code)
	data, _ := os.ReadFile(filepath.Join(park, "impl"))
	assert.Equal(t, "old\n", string(data))
}
