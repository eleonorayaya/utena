package workspace_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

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
	temps, err := filepath.Glob(filepath.Join(turnDir(home), "parent.*"))
	noErr(t, err)
	assert.Empty(t, temps)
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

func TestRegisterScript_ConcurrentSendersToOneAgentAllSucceed(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	var wg sync.WaitGroup
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command("sh", "-c", workspace.RegisterScript, "sh", "demo", "a1", fmt.Sprintf("demo.s%d", i), fmt.Sprintf("L%d", i))
			cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("sender %d: %v: %s", i, err, out)
			}
		}()
	}
	wg.Wait()

	parent, err := os.ReadFile(filepath.Join(turnDir(home), "parent"))
	noErr(t, err)
	assert.Regexp(t, "^demo\\.s[0-9]+\n$", string(parent))
	leases, err := filepath.Glob(filepath.Join(turnDir(home), "lease.*"))
	noErr(t, err)
	assert.Len(t, leases, 40)
}

func TestRegisterScript_RefreshTouchesTheLeaseAgain(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	lease := filepath.Join(turnDir(home), "lease.L1")
	old := time.Now().Add(-time.Hour)
	noErr(t, os.Chtimes(lease, old, old))

	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "", "L1")

	info, err := os.Stat(lease)
	noErr(t, err)
	assert.True(t, info.ModTime().After(old.Add(30*time.Minute)), "the lease was not touched: %s", info.ModTime())
}

func TestEndScript_TheMarkExistsWhenTheLeaseGoes(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	noErr(t, os.WriteFile(filepath.Join(turnDir(home), "turn"), []byte("3\n"), 0o600))
	shims, trace := t.TempDir(), filepath.Join(t.TempDir(), "trace")
	shim := "#!/bin/sh\nif [ -d \"$TURN/done.3\" ]; then echo marked > \"$TRACE\"; else echo unmarked > \"$TRACE\"; fi\nexec /bin/rm \"$@\"\n"
	noErr(t, os.WriteFile(filepath.Join(shims, "rm"), []byte(shim), 0o700))

	cmd := exec.Command("sh", "-c", workspace.EndScript, "sh", "demo", "a1", "L1", "done")
	cmd.Env = []string{"HOME=" + home, "PATH=" + shims + ":/usr/bin:/bin", "TURN=" + turnDir(home), "TRACE=" + trace}
	out, err := cmd.CombinedOutput()
	noErr(t, err, string(out))

	got, err := os.ReadFile(trace)
	noErr(t, err)
	assert.Equal(t, "marked\n", string(got))
}
