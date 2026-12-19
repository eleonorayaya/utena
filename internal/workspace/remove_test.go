package workspace_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/osfiles"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type env struct {
	t       *testing.T
	home    string
	utena   *testsupport.UtenaServer
	service *workspace.Service
}

func gitEnv(home string) []string {
	return append(os.Environ(), "HOME="+home, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
}

func git(t *testing.T, home, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv(home)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func newEnv(t *testing.T) *env {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	home := t.TempDir()
	utena := testsupport.NewUtenaServer(t)
	_, err := api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout).AddHost(context.Background(), "box", "unix:///box")
	require(t, err)
	runner := &rex.FakeRunner{}
	runner.OnRun = func(args []string) ([]byte, error) {
		switch {
		case len(args) > 1 && args[1] == "new":
			return []byte(`{"session_id":"session:step"}`), nil
		case slices.Contains(args, "ls"):
			return []byte(`{"sessions":[]}`), nil
		case slices.Contains(args, "kill"):
			return nil, nil
		case slices.Contains(args, "cp"):
			// rex cp -r -- :SRC DEST/ with SRC relative to the home directory.
			n := len(args)
			src := filepath.Join(home, strings.TrimPrefix(args[n-2], ":"))
			out, err := exec.Command("cp", "-r", src, args[n-1]).CombinedOutput()
			if err != nil {
				return nil, errors.New(string(out))
			}
			return out, nil
		}
		i := slices.Index(args, "--")
		if i < 0 || len(args) < i+5 || args[i+1] != "sh" || args[i+2] != "-c" {
			return nil, errors.New("unexpected call")
		}
		// Real rex run --wait gives back only the script's exit status: its output stays in the pane.
		cmd := exec.Command("sh", append([]string{"-c", args[i+3], "sh"}, args[i+5:]...)...)
		cmd.Env = gitEnv(home)
		_, err := cmd.Output()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, &rex.ExitError{Status: exitErr.ExitCode()}
		}
		return nil, err
	}
	return &env{t: t, home: home, utena: utena, service: workspace.NewService(rex.NewClient(runner), osfiles.OS{}, workspace.FixedSuffix("t0"), testsupport.PatientTimeout, api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout), workspace.Local{})}
}

func (e *env) source(name string) string {
	e.t.Helper()
	dir := filepath.Join(e.t.TempDir(), name)
	require(e.t, os.MkdirAll(dir, 0o755))
	git(e.t, e.home, dir, "init", "-q", "-b", "main")
	require(e.t, os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644))
	require(e.t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("ignored\n"), 0o644))
	git(e.t, e.home, dir, "add", ".")
	git(e.t, e.home, dir, "commit", "-q", "-m", "init")
	return dir
}

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) newWS(name string, checkouts ...workspace.CheckoutOptions) {
	e.t.Helper()
	ctx := context.Background()
	_, err := e.service.New(ctx, "", "box", name)
	require(e.t, err)
	for _, c := range checkouts {
		c.Workspace = name
		_, err := e.service.Checkout(ctx, "", c)
		require(e.t, err)
	}
}

func (e *env) path(parts ...string) string {
	return filepath.Join(append([]string{e.home, "utena"}, parts...)...)
}

func (e *env) exists(parts ...string) bool {
	_, err := os.Lstat(e.path(parts...))
	return err == nil
}

func (e *env) branches(repo string) []string {
	out := git(e.t, e.home, e.path("repos", repo+".git"), "for-each-ref", "--format=%(refname:short)", "refs/heads")
	return strings.Fields(out)
}

func (e *env) rm(name string) (int, string) {
	e.t.Helper()
	return e.rmForce(name, false)
}

func (e *env) rmForce(name string, force bool) (int, string) {
	e.t.Helper()
	_, _, err := e.service.Remove(context.Background(), "", "", name, force, &workspace.FakeClaims{})
	if err == nil {
		return 0, ""
	}
	var wsErr *workspace.Error
	if !errors.As(err, &wsErr) {
		e.t.Fatalf("not a workspace error: %v", err)
	}
	return wsErr.Code, err.Error()
}

func str(s string) *string { return &s }

func TestServiceRemove_DeletesWorkspaceWorktreesAndBranchesKeepsClones(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	a, b := e.source("api"), e.source("web")
	e.newWS("demo", workspace.CheckoutOptions{Repo: a}, workspace.CheckoutOptions{Repo: b, Branch: str("feature/x")})
	require(t, os.WriteFile(e.path("workspaces", "demo", "docs", "notes.md"), []byte("n"), 0o644))
	require(t, os.WriteFile(e.path("workspaces", "demo", "web", "ignored"), []byte("i"), 0o644))
	if got := e.branches("api"); !slices.Contains(got, "demo") {
		t.Fatalf("setup: branches %v", got)
	}

	code, msg := e.rm("demo")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if e.exists("workspaces", "demo") {
		t.Error("workspace directory remains")
	}
	for _, repo := range []string{"api", "web"} {
		if !e.exists("repos", repo+".git") {
			t.Errorf("bare clone %s removed", repo)
		}
		if out := git(t, e.home, e.path("repos", repo+".git"), "worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 1 {
			t.Errorf("%s worktrees remain: %s", repo, out)
		}
	}
	if got := e.branches("api"); !slices.Equal(got, []string{"main"}) {
		t.Errorf("api branches %v", got)
	}
	if got := e.branches("web"); !slices.Equal(got, []string{"main"}) {
		t.Errorf("web branches %v", got)
	}
}

func TestServiceRemove_DirtyWorktreeIsRefused(t *testing.T) {
	t.Parallel()

	for name, dirty := range map[string]func(e *env){
		"untracked": func(e *env) { require(t, os.WriteFile(e.path("workspaces", "demo", "api", "new"), []byte("n"), 0o644)) },
		"modified": func(e *env) {
			require(t, os.WriteFile(e.path("workspaces", "demo", "api", "f"), []byte("changed"), 0o644))
		},
	} {
		e := newEnv(t)
		e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
		dirty(e)

		code, msg := e.rm("demo")

		if code != 1 || !strings.Contains(msg, "run with --force to delete it anyway") {
			t.Errorf("%s: exit %d: %s", name, code, msg)
		}
		if !e.exists("workspaces", "demo", "api", "f") || !slices.Contains(e.branches("api"), "demo") {
			t.Errorf("%s: something was removed", name)
		}
	}
}

func TestServiceRemove_MissingWorkspaceExitsThree(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	code, msg := e.rm("nope")
	if code != 3 {
		t.Fatalf("exit %d: %s", code, msg)
	}
}

func TestServiceRemove_RefDeleteFailureKeepsWorkspaceAndRerunFinishes(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")}, workspace.CheckoutOptions{Repo: e.source("web")})
	lock := e.path("repos", "api.git", "refs", "heads", "demo.lock")
	require(t, os.WriteFile(lock, nil, 0o644))

	code, msg := e.rm("demo")

	if code != 4 || !strings.Contains(msg, "workspace directory was kept") || !strings.Contains(msg, "fix the checkout, then run workspace rm again") {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if !e.exists("workspaces", "demo", "docs") || !e.exists("workspaces", "demo", "api") {
		t.Error("workspace or failed checkout removed")
	}
	if e.exists("workspaces", "demo", "web") {
		t.Error("the other checkout was not finished")
	}
	if got := git(t, e.home, e.path("workspaces", "demo", "api"), "symbolic-ref", "--short", "HEAD"); got != "demo" {
		t.Errorf("worktree names %q", got)
	}

	require(t, os.Remove(lock))
	code, msg = e.rm("demo")

	if code != 0 {
		t.Fatalf("rerun exit %d: %s", code, msg)
	}
	if e.exists("workspaces", "demo") || !slices.Equal(e.branches("api"), []string{"main"}) {
		t.Errorf("rerun left workspace or branch: %v", e.branches("api"))
	}
}

func TestServiceRemove_DetachedWorktreeIsRemoved(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	git(t, e.home, e.path("workspaces", "demo", "api"), "checkout", "-q", "--detach")

	code, msg := e.rm("demo")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if e.exists("workspaces", "demo") {
		t.Error("workspace remains")
	}
	if !slices.Contains(e.branches("api"), "demo") {
		t.Error("a detached worktree has no branch to delete; demo was expected to stay")
	}
}

func TestServiceRemove_BrokenWorktreeFailsPreflight(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")}, workspace.CheckoutOptions{Repo: e.source("web")})
	require(t, os.WriteFile(e.path("workspaces", "demo", "api", ".git"), []byte("gitdir: /nonexistent\n"), 0o644))

	code, msg := e.rm("demo")

	if code != 4 || !strings.Contains(msg, "run with --force to delete it anyway") || !strings.HasPrefix(msg, "preflight: ") {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if !e.exists("workspaces", "demo", "web", "f") || !slices.Contains(e.branches("web"), "demo") {
		t.Error("something was removed")
	}
}

func TestServiceRemove_DefaultBranchOfBareCloneIsKept(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	git(t, e.home, e.path("workspaces", "demo", "api"), "checkout", "-q", "main")

	code, msg := e.rm("demo")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if e.exists("workspaces", "demo") {
		t.Error("workspace remains")
	}
	if !slices.Contains(e.branches("api"), "main") {
		t.Errorf("default branch deleted: %v", e.branches("api"))
	}
}
