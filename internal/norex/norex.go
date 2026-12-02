// Package norex keeps tests away from the real Rex. A package that tests
// anything touching Rex calls Run from its TestMain.
package norex

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	sentinel = "# utena-norex-stub"
	exitCode = 97
)

// Run puts a stub `rex` first on PATH, points HOME and REX_SERVER away from
// anything real, runs the tests, and fails the run if the stub was called. It
// returns the exit code and never calls os.Exit, so a caller can clean up.
func Run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "utena-norex-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "norex: temp dir:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()

	log := filepath.Join(dir, "calls.log")
	stub := filepath.Join(dir, "rex")
	if err := os.WriteFile(stub, []byte(stubScript(log)), 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "norex: write stub:", err)
		return 1
	}
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "norex: home dir:", err)
		return 1
	}

	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "REX_") {
			_ = os.Unsetenv(name)
		}
	}
	_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("REX_SERVER", "unix:///nonexistent/utena-test-no-rex.sock")

	if err := verify(stub); err != nil {
		fmt.Fprintln(os.Stderr, "norex:", err)
		return 1
	}

	code := m.Run()

	if calls, err := os.ReadFile(log); err == nil && len(calls) > 0 {
		fmt.Fprintf(os.Stderr, "norex: tests must not run rex, but these calls reached the stub:\n%s", calls)
		return 1
	}
	return code
}

func stubScript(log string) string {
	return "#!/bin/sh\n" + sentinel + "\n" +
		"printf '%s\\n' \"$*\" >> '" + strings.ReplaceAll(log, "'", "'\\''") + "'\n" +
		"echo 'tests must not run rex' >&2\n" +
		fmt.Sprintf("exit %d\n", exitCode)
}

// verify checks that `rex` resolves to the stub.
func verify(stub string) error {
	found, err := exec.LookPath("rex")
	if err != nil {
		return fmt.Errorf("rex not found on PATH after setup: %w", err)
	}
	if found != stub {
		return fmt.Errorf("rex resolves to %s, not the stub %s", found, stub)
	}
	body, err := os.ReadFile(found)
	if err != nil || !strings.Contains(string(body), "\n"+sentinel+"\n") {
		return fmt.Errorf("%s is not the stub", found)
	}
	return nil
}
