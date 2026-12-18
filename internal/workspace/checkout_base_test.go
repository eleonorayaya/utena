package workspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

// runCheckout runs the checkout script on the fixture's home against its source repo and returns the git
// content of the utenabase file in the git dir of the new checkout.
func runCheckout(t *testing.T, f checkoutFixture, base, branch string) string {
	t.Helper()
	return runCheckoutOn(t, f, base, branch, os.Getenv("PATH"))
}

func runCheckoutOn(t *testing.T, f checkoutFixture, base, branch, path string) string {
	t.Helper()
	mustNoErr(t, os.MkdirAll(f.dir("ws", "docs"), 0o700))
	cmd := exec.Command("sh", "-c", workspace.CheckoutScript, "sh", "ws", f.source(), "r", branch, base)
	cmd.Env = []string{"HOME=" + f.home, "PATH=" + path, "GIT_CONFIG_NOSYSTEM=1"}
	out, err := cmd.CombinedOutput()
	mustNoErr(t, err, string(out))
	gitDir, err := exec.Command("git", "-C", filepath.Join(f.home, "utena", "workspaces", "ws", "r"), "rev-parse", "--absolute-git-dir").Output()
	mustNoErr(t, err)
	got, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(gitDir)), "utenabase"))
	mustNoErr(t, err)
	return strings.TrimSpace(string(got))
}

func TestCheckoutScript_RecordsTheBaseTheCheckoutStartedFrom(t *testing.T) {
	t.Parallel()
	f := checkoutFixture{t: t, home: t.TempDir()}
	f.git(f.source(), "branch", "dev")

	assert.Equal(t, "origin/main", runCheckout(t, f, "", "b1"), "no --base: the repo's default branch")
	mustNoErr(t, os.RemoveAll(filepath.Join(f.home, "utena", "workspaces", "ws", "r")))
	f.git(f.bare("r"), "worktree", "prune")
	assert.Equal(t, "origin/dev", runCheckout(t, f, "dev", "b2"), "--base dev")
}

func TestCheckoutScript_AGitWarningOnStderrDoesNotChangeWhereTheBaseIsWritten(t *testing.T) {
	t.Parallel()
	f := checkoutFixture{t: t, home: t.TempDir()}
	real, err := exec.LookPath("git")
	mustNoErr(t, err)
	bin := t.TempDir()
	mustNoErr(t, os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\necho \"git: error: couldn't create cache file 'x'\" >&2\nexec "+real+" \"$@\"\n"), 0o700))

	assert.Equal(t, "origin/main", runCheckoutOn(t, f, "", "b1", bin+string(os.PathListSeparator)+os.Getenv("PATH")))
}

func mustNoErr(t *testing.T, err error, msg ...any) {
	t.Helper()
	if err != nil {
		t.Fatal(append([]any{err}, msg...)...)
	}
}
