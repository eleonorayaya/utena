package workspace_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func (e *env) plainClone(ws, name string) {
	e.t.Helper()
	dir := e.path("workspaces", ws, name)
	git(e.t, e.home, e.path("workspaces", ws), "clone", "-q", e.source(name+"-src"), dir)
	require(e.t, os.WriteFile(dir+"/f", []byte("stashed"), 0o644))
	git(e.t, e.home, dir, "stash", "-q")
	require(e.t, os.WriteFile(dir+"/g", []byte("g"), 0o644))
	git(e.t, e.home, dir, "add", "g")
	git(e.t, e.home, dir, "commit", "-q", "-m", "local")
}

func (e *env) commit(ws, name string) {
	e.t.Helper()
	dir := e.path("workspaces", ws, name)
	require(e.t, os.WriteFile(dir+"/new", []byte("n"), 0o644))
	git(e.t, e.home, dir, "add", "new")
	git(e.t, e.home, dir, "commit", "-q", "-m", "unpushed")
}

func TestServiceRemove_UnpushedCommitIsRefusedAndForceDeletes(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	e.commit("demo", "api")

	code, msg := e.rm("demo")

	if code != 1 || !strings.Contains(msg, "api: 1 commits not on any remote") || !strings.Contains(msg, "run with --force") {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if !e.exists("workspaces", "demo", "api", "new") {
		t.Fatal("refusal touched the checkout")
	}

	code, msg = e.rmForce("demo", true)

	if code != 0 {
		t.Fatalf("force exit %d: %s", code, msg)
	}
	if e.exists("workspaces", "demo") || !slices.Equal(e.branches("api"), []string{"main"}) {
		t.Errorf("force left the workspace or branch %v", e.branches("api"))
	}
}

func TestServiceRemove_PlainCloneListsEveryFindingAndForceDeletesIt(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	e.commit("demo", "api")
	e.plainClone("demo", "zed")

	code, msg := e.rm("demo")

	for _, want := range []string{"zed: unknown clone", "zed: 1 stashes", "zed: 1 commits not on any remote", "api: 1 commits not on any remote"} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in %s", want, msg)
		}
	}
	if code != 1 || strings.Index(msg, "api:") > strings.Index(msg, "zed:") {
		t.Errorf("exit %d, lines out of directory order: %s", code, msg)
	}

	code, msg = e.rmForce("demo", true)

	if code != 0 || strings.Contains(msg, "fatal") {
		t.Fatalf("force exit %d: %s", code, msg)
	}
	if e.exists("workspaces", "demo") || !slices.Equal(e.branches("api"), []string{"main"}) {
		t.Errorf("force left the workspace or branch %v", e.branches("api"))
	}
	if out := git(t, e.home, e.path("repos", "api.git"), "worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 1 {
		t.Errorf("registration remains: %s", out)
	}
}

func TestServiceRemove_ForceReturnsTheFindingsItDeleted(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	e.commit("demo", "api")

	_, findings, err := e.service.Remove(context.Background(), "", "", "demo", true, &workspace.FakeClaims{})

	if err != nil || !strings.Contains(findings, "api: 1 commits not on any remote") {
		t.Fatalf("findings %q, err %v", findings, err)
	}
	if e.exists("workspaces", "demo") || e.exists(".rm-findings.demo") {
		t.Error("workspace or findings file remains")
	}
}

func TestServiceRemove_ForceOnAMissingWorkspaceExitsThree(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	if code, msg := e.rmForce("nope", true); code != 3 {
		t.Fatalf("exit %d: %s", code, msg)
	}
}

func TestServiceRemove_ForceOnALockedWorktreeFailsAndKeepsTheDirectory(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	git(t, e.home, e.path("repos", "api.git"), "worktree", "lock", e.path("workspaces", "demo", "api"))

	code, msg := e.rmForce("demo", true)

	if code != 4 || !strings.Contains(msg, "workspace directory was kept") {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if !e.exists("workspaces", "demo", "api") {
		t.Error("directory removed")
	}
}

func TestServiceRemove_UnreadableCheckoutIsRefusedAndForceDeletesTheDirectory(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	require(t, os.WriteFile(e.path("workspaces", "demo", "api", ".git"), []byte("gitdir: /nonexistent\n"), 0o644))

	code, msg := e.rm("demo")
	if code != 4 || !strings.Contains(msg, "api: status failed") || !strings.Contains(msg, "leaves the checkout's branch") {
		t.Fatalf("exit %d: %s", code, msg)
	}

	code, msg = e.rmForce("demo", true)
	if code != 0 || e.exists("workspaces", "demo") {
		t.Fatalf("force exit %d: %s", code, msg)
	}
}

func TestServiceRemove_PlainCloneWithNoCommitsIsRefusedAsUnreadable(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	e.newWS("demo", workspace.CheckoutOptions{Repo: e.source("api")})
	empty := e.path("workspaces", "demo", "empty")
	require(t, os.MkdirAll(empty, 0o755))
	git(t, e.home, empty, "init", "-q", "-b", "main")

	code, msg := e.rm("demo")
	if code != 4 || !strings.Contains(msg, "empty: unpushed commits unreadable") {
		t.Fatalf("exit %d: %s", code, msg)
	}

	code, msg = e.rmForce("demo", true)
	if code != 0 || e.exists("workspaces", "demo") {
		t.Fatalf("force exit %d: %s", code, msg)
	}
}
