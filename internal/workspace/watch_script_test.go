package workspace_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

// exitOf runs a turn script and returns its exit status.
func exitOf(t *testing.T, home, script string, args ...string) int {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	noErr(t, err)
	return 0
}

func TestCountScript_AddsOnePerTurn(t *testing.T) {
	t.Parallel()
	home := t.TempDir()

	runTurnScript(t, home, workspace.CountScript, "demo", "a1")
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")

	turn, err := os.ReadFile(filepath.Join(turnDir(home), "turn"))
	noErr(t, err)
	assert.Equal(t, "2\n", string(turn))
}

func TestClaimScript_OneClaimPerTurn(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")

	assert.Equal(t, 0, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"))
	assert.Equal(t, 10, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"), "the turn is marked")
	assert.DirExists(t, filepath.Join(turnDir(home), "done.1"))
}

func TestClaimScript_StopsWhenACallMarkedTheTurnFirst(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")
	runTurnScript(t, home, workspace.EndScript, "demo", "a1", "L1", "done")

	assert.Equal(t, 10, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"))
}

func TestClaimScript_StopsForALiveLeaseAndIgnoresAnOldOne(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")

	assert.Equal(t, 10, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"), "a call waits")

	home = t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")
	old := time.Now().Add(-2 * time.Minute)
	noErr(t, os.Chtimes(filepath.Join(turnDir(home), "lease.L1"), old, old))

	assert.Equal(t, 0, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"), "a dead call's lease aged out")
}

func TestClaimScript_ALeaseWithinTheWindowIsAliveAtASmallStuckValue(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "L1")
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")
	touched := time.Now().Add(-45 * time.Second)
	noErr(t, os.Chtimes(filepath.Join(turnDir(home), "lease.L1"), touched, touched))

	// 2 is what a stuck window of 60s or less gives.
	assert.Equal(t, 10, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "2"))
}

func TestClaimScript_NoTurnDirectoryMeansNoParent(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 10, exitOf(t, t.TempDir(), workspace.ClaimScript, "demo", "a1", "1"))
}

func TestFromScript_IsTakenByTheClaimOnce(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.FromScript, "demo", "a1", "demo.b2")
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")

	assert.Equal(t, 0, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"))

	taken, err := os.ReadFile(filepath.Join(turnDir(home), "from.taken"))
	noErr(t, err)
	assert.Equal(t, "demo.b2\n", string(taken))
	assert.NoFileExists(t, filepath.Join(turnDir(home), "from"))

	runTurnScript(t, home, workspace.CountScript, "demo", "a1")
	assert.Equal(t, 0, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"))
	assert.NoFileExists(t, filepath.Join(turnDir(home), "from.taken"), "the next turn has no from")
}

func TestClaimScript_TheCounterContinuesSoAnOldDoneMarkHidesNoNewTurn(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")
	assert.Equal(t, 0, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"))

	// The agent is removed and its name reused: the files stay, the counter goes on.
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")

	assert.Equal(t, 0, exitOf(t, home, workspace.ClaimScript, "demo", "a1", "1"), "done.1 does not hide turn 2")
	assert.DirExists(t, filepath.Join(turnDir(home), "done.2"))
}

func TestEndScript_ConsumesFrom(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.FromScript, "demo", "a1", "demo.b2")
	runTurnScript(t, home, workspace.CountScript, "demo", "a1")
	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "", "L1")

	runTurnScript(t, home, workspace.EndScript, "demo", "a1", "L1", "done")

	assert.NoFileExists(t, filepath.Join(turnDir(home), "from"))
}

func TestRegisterScript_ANewSendClearsFrom(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	runTurnScript(t, home, workspace.FromScript, "demo", "a1", "demo.b2")

	runTurnScript(t, home, workspace.RegisterScript, "demo", "a1", "demo.lead", "")

	assert.NoFileExists(t, filepath.Join(turnDir(home), "from"))
}
