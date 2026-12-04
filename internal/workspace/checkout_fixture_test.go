package workspace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type checkoutFixture struct {
	t    *testing.T
	home string
}

func (f checkoutFixture) git(dir string, args ...string) {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"HOME=" + f.home, "PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@example.invalid", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@example.invalid",
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func (f checkoutFixture) source() string {
	f.t.Helper()
	src := filepath.Join(f.home, "src")
	if _, err := os.Stat(src); err == nil {
		return src
	}
	if err := os.MkdirAll(src, 0o700); err != nil {
		f.t.Fatal(err)
	}
	f.git(src, "-c", "init.defaultBranch=main", "init", "-q")
	f.git(src, "commit", "-q", "--allow-empty", "-m", "x")
	return src
}

func (f checkoutFixture) bare(repo string) string {
	f.t.Helper()
	bare := filepath.Join(f.home, "utena", "repos", repo+".git")
	if _, err := os.Stat(bare); err == nil {
		return bare
	}
	if err := os.MkdirAll(filepath.Dir(bare), 0o700); err != nil {
		f.t.Fatal(err)
	}
	f.git(f.home, "clone", "-q", "--bare", f.source(), bare)
	return bare
}

func (f checkoutFixture) worktree(ws, name, repo string) string {
	f.t.Helper()
	path := filepath.Join(f.home, "utena", "workspaces", ws, name)
	f.git(f.bare(repo), "worktree", "add", "-q", "-b", "b-"+ws+"-"+name, path, "main")
	return path
}

func (f checkoutFixture) clone(ws, name string) string {
	f.t.Helper()
	path := filepath.Join(f.home, "utena", "workspaces", ws, name)
	f.git(f.home, "clone", "-q", f.source(), path)
	return path
}

func (f checkoutFixture) dir(ws, name string) string {
	f.t.Helper()
	path := filepath.Join(f.home, "utena", "workspaces", ws, name)
	if err := os.MkdirAll(path, 0o700); err != nil {
		f.t.Fatal(err)
	}
	return path
}
