package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@b", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@b", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
}

// diffWorld is a task ut-1.1 held by ws.impl, with a checkout r in the workspace ws that has a bare
// repo behind it (default branch main) and records origin/main as its base.
type diffWorld struct {
	*projectWorld
	checkout string
	home     string
}

func newDiffWorld(t *testing.T, record bool) *diffWorld {
	t.Helper()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyFor("show", list(markedTask("ut-1.1", "ws.impl", "utena:approver:person:ann")), "", 0)
	p.withAgent("ws", "impl")
	home := t.TempDir()
	p.env.userHomeDir = func() (string, error) { return home, nil }
	src := filepath.Join(home, "src")
	require.NoError(t, os.MkdirAll(src, 0o755))
	gitIn(t, src, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(src, "a.txt"), "one\ntwo\n")
	gitIn(t, src, "add", ".")
	gitIn(t, src, "commit", "-q", "-m", "init")
	bare := filepath.Join(home, "utena", "repos", "r.git")
	require.NoError(t, os.MkdirAll(filepath.Dir(bare), 0o755))
	gitIn(t, home, "clone", "-q", "--bare", src, bare)
	gitIn(t, bare, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	gitIn(t, bare, "fetch", "-q", "origin")
	checkout := filepath.Join(home, "utena", "workspaces", "ws", "r")
	gitIn(t, bare, "worktree", "add", "-q", "-b", "feat", checkout, "origin/main")
	if record {
		recordBase(t, checkout, "origin/main\n")
	}
	return &diffWorld{projectWorld: p, checkout: checkout, home: home}
}

// recordBase writes the base the checkout was made from, as workspace checkout does. The git dir comes
// from stdout alone: gitIn merges stderr, which a tool wrapper may add lines to.
func recordBase(t *testing.T, checkout, base string) {
	t.Helper()
	out, err := exec.Command("git", "-C", checkout, "rev-parse", "--absolute-git-dir").Output()
	require.NoError(t, err)
	gitDir := strings.TrimSpace(string(out))
	require.True(t, filepath.IsAbs(gitDir), "git dir %q", gitDir)
	writeFile(t, filepath.Join(gitDir, "utenabase"), base)
}

// noisyGit is a PATH with a git first that warns on stderr before it runs the real one.
func noisyGit(t *testing.T) string {
	t.Helper()
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := t.TempDir()
	script := "#!/bin/sh\necho \"git: error: couldn't create cache file 'x' (errno=1)\" >&2\nexec " + real + " \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o700))
	return dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

func TestCheckoutBase_AGitWarningOnStderrDoesNotChangeThePath(t *testing.T) {
	d := newDiffWorld(t, false)
	recordBase(t, d.checkout, "origin/next\n")
	t.Setenv("PATH", noisyGit(t))

	base, source, err := checkoutBase(t.Context(), d.home, d.checkout, "r")

	require.NoError(t, err)
	assert.Equal(t, "origin/next", base)
	assert.Empty(t, source)
}

func (d *diffWorld) done() (int, string, string) {
	return d.runAs("ws", "impl", "work", "done", "ut-1.1")
}

func TestWorkDone_CapturesTheDiffOfEachChangedCheckoutOnce(t *testing.T) {
	t.Parallel()
	d := newDiffWorld(t, true)

	code, _, stderr := d.done()
	require.Equal(t, 0, code, stderr)
	code, _, _ = d.run("artifact", "get", "ut-1.1", "diff-r")
	assert.NotEqual(t, 0, code, "a clean checkout uploads nothing")

	writeFile(t, filepath.Join(d.checkout, "b.txt"), "committed\n")
	gitIn(t, d.checkout, "add", ".")
	gitIn(t, d.checkout, "commit", "-q", "-m", "b")
	writeFile(t, filepath.Join(d.checkout, "a.txt"), "one\nthree\n")
	writeFile(t, filepath.Join(d.checkout, "c.txt"), "untracked\n")
	other := filepath.Join(d.home, "utena", "workspaces", "ws", "docs")
	writeFile(t, filepath.Join(other, "x.txt"), "not a checkout\n")

	code, _, stderr = d.done()
	require.Equal(t, 0, code, stderr)
	code, stdout, stderr := d.run("artifact", "get", "ut-1.1", "diff-r")
	require.Equal(t, 0, code, stderr)
	assert.True(t, strings.HasPrefix(stdout, "# utena-diff\n# repo: r\n# base: origin/main "), stdout)
	assert.Contains(t, stdout, " (merge-base)\n# head: ")
	for _, want := range []string{"diff --git a/b.txt b/b.txt", "+committed", "-two", "+three", "diff --git a/c.txt b/c.txt", "+untracked"} {
		assert.Contains(t, stdout, want)
	}
	assert.NotContains(t, stdout, "docs")

	code, _, stderr = d.done()
	require.Equal(t, 0, code, stderr)
	code, stdout, _ = d.run("artifact", "show", "ut-1.1", "diff-r")
	require.Equal(t, 0, code)
	assert.Len(t, strings.Split(strings.TrimSpace(stdout), "\n"), 2, "the header and one version: %s", stdout)

	gitIn(t, d.checkout, "checkout", "-q", "--", "a.txt")
	gitIn(t, d.checkout, "reset", "-q", "--hard", "origin/main")
	require.NoError(t, os.Remove(filepath.Join(d.checkout, "c.txt")))
	code, _, stderr = d.done()
	require.Equal(t, 0, code, stderr)
	code, stdout, _ = d.run("artifact", "show", "ut-1.1", "diff-r")
	require.Equal(t, 0, code)
	assert.Len(t, strings.Split(strings.TrimSpace(stdout), "\n"), 3, "a header-only version follows: %s", stdout)
}

// The agent starts from next, makes its own branch and resets onto it; the checkout was made with --base next.
func TestWorkDone_ABaseNextCheckoutIsDiffedAgainstNextAfterABranchSwitch(t *testing.T) {
	t.Parallel()
	d := newDiffWorld(t, false)
	bare := filepath.Join(d.home, "utena", "repos", "r.git")
	gitIn(t, bare, "branch", "next", "main")
	writeFile(t, filepath.Join(d.checkout, "n.txt"), "on next\n")
	gitIn(t, d.checkout, "add", ".")
	gitIn(t, d.checkout, "commit", "-q", "-m", "next work")
	gitIn(t, bare, "update-ref", "refs/remotes/origin/next", "feat")
	gitIn(t, d.checkout, "checkout", "-q", "-b", "task-branch")
	recordBase(t, d.checkout, "origin/next\n")
	writeFile(t, filepath.Join(d.checkout, "c.txt"), "mine\n")

	code, _, stderr := d.done()
	require.Equal(t, 0, code, stderr)
	code, stdout, _ := d.run("artifact", "get", "ut-1.1", "diff-r")
	require.Equal(t, 0, code)
	assert.Contains(t, stdout, "# base: origin/next ")
	assert.Contains(t, stdout, " (merge-base)\n")
	assert.Contains(t, stdout, "+mine")
	assert.NotContains(t, stdout, "n.txt", "next's own work is not the task's change")
}

func TestWorkDone_WithoutARecordedBaseTheHeaderSaysWhereItCameFrom(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		unsetUpstream bool
		want          string
	}{
		"the upstream":       {false, "(merge-base; base not recorded, the branch's upstream)"},
		"the default branch": {true, "(merge-base; base not recorded, the repo's default branch)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := newDiffWorld(t, false)
			if tc.unsetUpstream {
				gitIn(t, d.checkout, "branch", "--unset-upstream")
			}
			writeFile(t, filepath.Join(d.checkout, "c.txt"), "untracked\n")

			code, _, stderr := d.done()
			require.Equal(t, 0, code, stderr)
			code, stdout, _ := d.run("artifact", "get", "ut-1.1", "diff-r")
			require.Equal(t, 0, code)
			assert.Contains(t, stdout, "# base: origin/main ")
			assert.Contains(t, stdout, tc.want)
			assert.Contains(t, stdout, "+untracked")
		})
	}
}

func TestWorkDone_ACaptureFailureExitsOneNamingTheRepo(t *testing.T) {
	t.Parallel()
	tests := map[string]func(*testing.T, *diffWorld){
		"no base": func(t *testing.T, d *diffWorld) {
			require.NoError(t, os.RemoveAll(filepath.Join(d.home, "utena", "repos", "r.git")))
		},
		"a base that is not there": func(t *testing.T, d *diffWorld) {
			recordBase(t, d.checkout, "origin/gone\n")
		},
		"over the cap": func(t *testing.T, d *diffWorld) {
			writeFile(t, filepath.Join(d.checkout, "big.txt"), strings.Repeat("x", 2<<20))
		},
	}
	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := newDiffWorld(t, name != "no base")
			writeFile(t, filepath.Join(d.checkout, "c.txt"), "x\n")
			setup(t, d)

			code, _, stderr := d.done()

			assert.Equal(t, 1, code, stderr)
			assert.Contains(t, stderr, "capture the diff of r")
			assert.Empty(t, d.writes())
		})
	}
}

func TestWorkDone_AWorkspaceFolderThatIsNotThereHasNoCheckouts(t *testing.T) {
	t.Parallel()
	d := newDiffWorld(t, true)
	require.NoError(t, os.RemoveAll(filepath.Join(d.home, "utena", "workspaces")))

	code, _, stderr := d.done()

	assert.Equal(t, 0, code, stderr)
}

func TestWorkDone_APersonAndAGoalCaptureNothing(t *testing.T) {
	t.Parallel()
	d := newDiffWorld(t, true)
	writeFile(t, filepath.Join(d.checkout, "c.txt"), "x\n")
	d.shim.ReplyFor("show", list(markedTask("ut-1.1", "owner", "utena:approver:person:ann")), "", 0)

	code, _, stderr := d.run("work", "done", "ut-1.1")
	require.Equal(t, 0, code, stderr)
	code, _, _ = d.run("artifact", "get", "ut-1.1", "diff-r")
	assert.NotEqual(t, 0, code)

	d.shim.ReplyFor("show", `[{"id":"ut-1.1","title":"G","status":"in_progress","issue_type":"epic","assignee":"ws.impl","labels":["project:alpha"]}]`, "", 0)
	d.shim.ReplyFor("children", "[]", "", 0)
	code, _, stderr = d.done()
	require.Equal(t, 0, code, stderr)
	code, _, _ = d.run("artifact", "get", "ut-1.1", "diff-r")
	assert.NotEqual(t, 0, code)
}
