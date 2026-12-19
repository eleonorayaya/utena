package workspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func runTurnScript(t *testing.T, home, script string, args ...string) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	noErr(t, err, string(out))
}

func turnDir(home string) string {
	return filepath.Join(home, "utena", "workspaces", "demo", ".utena", "turn", "a1")
}

func TestRegisterScript_WritesTheParentLastSenderWinsAndTakesTheLease(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "person:ann", "")

	parent, err := os.ReadFile(filepath.Join(turnDir(home), "parent"))
	noErr(t, err)
	assert.Equal(t, "person:ann\n", string(parent))
	assert.FileExists(t, filepath.Join(turnDir(home), "lease.L1"))
	assert.NoFileExists(t, filepath.Join(turnDir(home), "parent.tmp"))
}

func TestRegisterScript_RefreshLeavesTheParentAlone(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")

	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "", "L1")

	parent, err := os.ReadFile(filepath.Join(turnDir(home), "parent"))
	noErr(t, err)
	assert.Equal(t, "demo.lead\n", string(parent))
}

func TestEndScript_MarksTheTurnOnceThenRemovesTheLease(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	noErr(t, os.WriteFile(filepath.Join(turnDir(home), "turn"), []byte("3\n"), 0o600))

	runTurnScript(t, home, workspace.EndScript, "demo", "a1", "L1", "done")
	runTurnScript(t, home, workspace.EndScript, "demo", "a1", "L1", "done")

	assert.DirExists(t, filepath.Join(turnDir(home), "done.3"))
	assert.NoFileExists(t, filepath.Join(turnDir(home), "lease.L1"))
	done, err := filepath.Glob(filepath.Join(turnDir(home), "done.*"))
	noErr(t, err)
	assert.Len(t, done, 1)
}

func TestEndScript_WithoutATurnFileMarksTurnZero(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")

	runTurnScript(t, home, workspace.EndScript, "demo", "a1", "L1", "done")

	assert.DirExists(t, filepath.Join(turnDir(home), "done.0"))
}

func TestEndScript_WithoutTheMarkOnlyRemovesTheLease(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")

	runTurnScript(t, home, workspace.EndScript, "demo", "a1", "L1", "")

	assert.NoFileExists(t, filepath.Join(turnDir(home), "lease.L1"))
	done, err := filepath.Glob(filepath.Join(turnDir(home), "done.*"))
	noErr(t, err)
	assert.Empty(t, done)
}

func noErr(t *testing.T, err error, msg ...any) {
	t.Helper()
	if err != nil {
		t.Fatal(append([]any{err}, msg...)...)
	}
}
