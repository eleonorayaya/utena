// Package norex keeps tests away from the real Rex and the real bd. A package
// that tests anything touching either calls Run from its TestMain.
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

// Run puts stub `rex` and `bd` programs first on PATH, points HOME and
// REX_SERVER away from anything real, unsets BEADS_* and BD_* and sets
// DO_NOT_TRACK=1, runs the tests, and fails the run if a stub was called. It
// returns the exit code and never calls os.Exit, so a caller can clean up.
func Run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "utena-norex-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "norex: temp dir:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()

	stubs := map[string]string{}
	logs := map[string]string{}
	for _, name := range []string{"rex", "bd"} {
		logs[name] = filepath.Join(dir, name+"-calls.log")
		stubs[name] = filepath.Join(dir, name)
		if err := os.WriteFile(stubs[name], []byte(stubScript(name, logs[name])), 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "norex: write stub:", err)
			return 1
		}
	}
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, "norex: home dir:", err)
		return 1
	}

	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "REX_") || strings.HasPrefix(name, "BEADS_") || strings.HasPrefix(name, "BD_") {
			_ = os.Unsetenv(name)
		}
	}
	_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("REX_SERVER", "unix:///nonexistent/utena-test-no-rex.sock")
	_ = os.Setenv("DO_NOT_TRACK", "1")

	for _, name := range []string{"rex", "bd"} {
		if err := verify(name, stubs[name]); err != nil {
			fmt.Fprintln(os.Stderr, "norex:", err)
			return 1
		}
	}

	code := m.Run()

	for _, name := range []string{"rex", "bd"} {
		if calls, err := os.ReadFile(logs[name]); err == nil && len(calls) > 0 {
			fmt.Fprintf(os.Stderr, "norex: tests must not run %s, but these calls reached the stub:\n%s", name, calls)
			code = 1
		}
	}
	return code
}

func stubScript(name, log string) string {
	return "#!/bin/sh\n" + sentinel + "\n" +
		"printf '%s\\n' \"$*\" >> '" + strings.ReplaceAll(log, "'", "'\\''") + "'\n" +
		"echo 'tests must not run " + name + "' >&2\n" +
		fmt.Sprintf("exit %d\n", exitCode)
}

// verify checks that `name` resolves to its stub.
func verify(name, stub string) error {
	found, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("%s not found on PATH after setup: %w", name, err)
	}
	if found != stub {
		return fmt.Errorf("%s resolves to %s, not the stub %s", name, found, stub)
	}
	body, err := os.ReadFile(found)
	if err != nil || !strings.Contains(string(body), "\n"+sentinel+"\n") {
		return fmt.Errorf("%s is not the stub", found)
	}
	return nil
}
