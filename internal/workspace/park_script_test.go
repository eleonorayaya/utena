package workspace_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func parkMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func runPark(t *testing.T, home string, args ...string) int {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", workspace.ParkScript, "sh"}, args...)...)
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	parkMust(t, err)
	return 0
}

func parkHome(t *testing.T, withWorkspace bool) (home, requestDir string) {
	t.Helper()
	home = filepath.Join(t.TempDir(), "home")
	root := filepath.Join(home, "utena", "workspaces", "demo")
	if withWorkspace {
		parkMust(t, os.MkdirAll(root, 0o700))
	} else {
		parkMust(t, os.MkdirAll(home, 0o700))
	}
	return home, filepath.Join(root, ".utena", "park")
}

func TestParkScript_WritesTheRequestOneArgumentPerLine(t *testing.T) {
	t.Parallel()
	home, park := parkHome(t, true)

	code := runPark(t, home, "demo", "impl", "--ready", "--tag", "a-b", "it's \"x\" $(y)")

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(filepath.Join(park, "impl"))
	parkMust(t, err)
	assert.Equal(t, "--ready\n--tag\na-b\nit's \"x\" $(y)\n", string(data))
	assert.NoFileExists(t, filepath.Join(park, "impl.tmp"))
}

func TestParkScript_ReplacesARequestThatIsAlreadyThere(t *testing.T) {
	t.Parallel()
	home, park := parkHome(t, true)
	parkMust(t, os.MkdirAll(park, 0o700))
	parkMust(t, os.WriteFile(filepath.Join(park, "impl"), []byte("old\n"), 0o600))

	code := runPark(t, home, "demo", "impl", "--blocked", "go")

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(filepath.Join(park, "impl"))
	parkMust(t, err)
	assert.Equal(t, "--blocked\ngo\n", string(data))
}

func TestParkScript_AWorkspaceThatIsNotThereExitsEightAndWritesNothing(t *testing.T) {
	t.Parallel()
	home, park := parkHome(t, false)

	code := runPark(t, home, "demo", "impl", "--ready", "go")

	assert.Equal(t, 8, code)
	assert.NoDirExists(t, park)
}

func TestParkScript_AnUnwritableRequestDirectoryExitsFortyTwo(t *testing.T) {
	t.Parallel()
	home, park := parkHome(t, true)
	parkMust(t, os.MkdirAll(filepath.Dir(park), 0o700))
	parkMust(t, os.WriteFile(park, []byte("a file, not a directory"), 0o600))

	code := runPark(t, home, "demo", "impl", "--ready", "go")

	assert.Equal(t, 42, code)
}
