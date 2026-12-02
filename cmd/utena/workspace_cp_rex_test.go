//go:build rex

package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/osfiles"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type throwawayServer struct {
	endpoint string
	home     string
	env      []string
}

func startServer(t *testing.T, base, name string) throwawayServer {
	t.Helper()
	dir := filepath.Join(base, name)
	home := filepath.Join(dir, "home")
	for _, d := range []string{home, filepath.Join(dir, "state")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dir, "init.lua")
	if err := os.WriteFile(config, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	endpoint := "unix://" + filepath.Join(dir, "rex.sock")

	env := []string{"HOME=" + home}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "HOME=") && !strings.HasPrefix(kv, "REX_") {
			env = append(env, kv)
		}
	}
	log, err := os.Create(filepath.Join(dir, "server.log"))
	if err != nil {
		t.Fatal(err)
	}
	server := exec.Command("rex", "server", "run", "--listen", endpoint, "--state-dir", filepath.Join(dir, "state"), "--config", config, "--restore=false")
	server.Env = env
	server.Stdout, server.Stderr = log, log
	if err := server.Start(); err != nil {
		t.Fatalf("start server %s: %v", name, err)
	}
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
		_ = log.Close()
	})

	deadline := time.Now().Add(15 * time.Second)
	for {
		out, err := rexRun(env, "--autostart=false", "-S", endpoint, "new", name)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server %s: no session after 15s: %v: %s", name, err, out)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return throwawayServer{endpoint: endpoint, home: home, env: env}
}

func rexRun(env []string, args ...string) (string, error) {
	cmd := exec.Command("rex", args...)
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func missing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s exists (err %v)", path, err)
	}
}

func TestWorkspaceCp_CopiesBetweenTwoRexServersWithDistinctHomes(t *testing.T) {
	if _, err := exec.LookPath("rex"); err != nil {
		t.Fatalf("task test-rex needs the rex command on PATH: %v", err)
	}
	realHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	base, err := os.MkdirTemp("", "rxcp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })

	a := startServer(t, base, "a")
	b := startServer(t, base, "b")
	homeA, errA := filepath.EvalSymlinks(a.home)
	homeB, errB := filepath.EvalSymlinks(b.home)
	if errA != nil || errB != nil {
		t.Fatalf("resolve homes: %v %v", errA, errB)
	}
	if homeA == homeB || homeA == realHome || homeB == realHome {
		t.Fatalf("homes are not distinct: %s %s %s", homeA, homeB, realHome)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	service := workspace.NewService(rex.NewClient(rex.NewExec("rex")), osfiles.OS{}, workspace.FixedSuffix("t0"), time.Second, unset())
	const src, dst = "cpsrc-rextest", "cpdst-rextest"
	if _, err := service.New(ctx, a.endpoint, src); err != nil {
		t.Fatalf("new %s: %v", src, err)
	}
	if _, err := service.New(ctx, b.endpoint, dst); err != nil {
		t.Fatalf("new %s: %v", dst, err)
	}

	srcDocs := filepath.Join(homeA, "utena", "workspaces", src, "docs")
	dstDocs := filepath.Join(homeB, "utena", "workspaces", dst, "docs")
	writeFile(t, filepath.Join(srcDocs, "a.md"), "from a")
	writeFile(t, filepath.Join(srcDocs, "sub", "b.md"), "b")
	writeFile(t, filepath.Join(srcDocs, "sub", "deep", "c.md"), "c")
	writeFile(t, filepath.Join(dstDocs, "a.md"), "OLD")
	writeFile(t, filepath.Join(dstDocs, "sub", "keep.md"), "kept")

	copyOpts := func(srcPath, dstPath string) workspace.CopyOptions {
		return workspace.CopyOptions{SrcServer: a.endpoint, DstServer: b.endpoint, Src: srcPath, Dst: dstPath}
	}

	if err := service.Copy(ctx, copyOpts(src+":a.md", dst+":a.md")); err != nil {
		t.Fatalf("copy file: %v", err)
	}
	if got := readFile(t, filepath.Join(dstDocs, "a.md")); got != "from a" {
		t.Errorf("a.md: got %q", got)
	}

	if err := service.Copy(ctx, copyOpts(src+":sub", dst)); err != nil {
		t.Fatalf("copy directory: %v", err)
	}
	for file, want := range map[string]string{"b.md": "b", filepath.Join("deep", "c.md"): "c", "keep.md": "kept"} {
		if got := readFile(t, filepath.Join(dstDocs, "sub", file)); got != want {
			t.Errorf("sub/%s: got %q, want %q", file, got, want)
		}
	}

	missing(t, filepath.Join(homeA, "utena", "workspaces", dst))
	missing(t, filepath.Join(homeB, "utena", "workspaces", src))
	missing(t, filepath.Join(realHome, "utena", "workspaces", src))
	missing(t, filepath.Join(realHome, "utena", "workspaces", dst))
}

func TestWorkspaceCheckout_WithoutASessionLeavesTheSessionListUnchanged(t *testing.T) {
	if _, err := exec.LookPath("rex"); err != nil {
		t.Fatalf("task test-rex needs the rex command on PATH: %v", err)
	}
	base, err := os.MkdirTemp("", "rxco")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	a := startServer(t, base, "a")

	source := filepath.Join(base, "src", "r")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	gitEnv := append(a.env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = source, gitEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	record := testsupport.NewRecordServer(t)
	client := newTestClient(record.URL, 10*time.Second)
	service := workspace.NewService(rex.NewClient(rex.NewExec("rex")), osfiles.OS{}, randomSuffix, time.Second, client)
	const ws = "cosess-rextest"
	var addOut, addErr bytes.Buffer
	if code := run(ctx, []string{"repo", "add", "corepo", source}, &addOut, &addErr, services{workspace: service, record: client}); code != 0 {
		t.Fatalf("repo add: exit %d: %s", code, addErr.String())
	}
	if _, err := service.New(ctx, a.endpoint, ws); err != nil {
		t.Fatalf("new %s: %v", ws, err)
	}

	before, err := rexRun(a.env, "--autostart=false", "-S", a.endpoint, "ls", "--json")
	if err != nil {
		t.Fatalf("ls: %v: %s", err, before)
	}
	if _, err := service.Checkout(ctx, a.endpoint, workspace.CheckoutOptions{Workspace: ws, Repo: "corepo"}); err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if got := record.Rows(t); !slices.Equal(got, []string{ws + "/corepo"}) {
		t.Errorf("record rows: %v", got)
	}
	after, err := rexRun(a.env, "--autostart=false", "-S", a.endpoint, "ls", "--json")
	if err != nil {
		t.Fatalf("ls: %v: %s", err, after)
	}
	if before != after {
		t.Errorf("session list changed:\nbefore %s\nafter  %s", before, after)
	}
	if _, err := os.Stat(filepath.Join(a.home, "utena", "workspaces", ws, "corepo", ".git")); err != nil {
		t.Errorf("checkout not made: %v", err)
	}
}

func TestComplete_ListsWorkspacesAndSessionsFromARealRexServer(t *testing.T) {
	if _, err := exec.LookPath("rex"); err != nil {
		t.Fatalf("task test-rex needs the rex command on PATH: %v", err)
	}
	base, err := os.MkdirTemp("", "rxcm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	a := startServer(t, base, "a")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := rex.NewClient(rex.NewExec("rex"))
	svc := services{workspace: workspace.NewService(client, osfiles.OS{}, workspace.FixedSuffix("t0"), time.Second, unset()), rex: client}
	const ws = "compl-rextest"
	if _, err := svc.workspace.New(ctx, a.endpoint, ws); err != nil {
		t.Fatalf("new %s: %v", ws, err)
	}
	if _, err := svc.workspace.Start(ctx, rex.Target{Server: a.endpoint}, ws); err != nil {
		t.Fatalf("start %s: %v", ws, err)
	}
	writeFile(t, filepath.Join(a.home, "utena", "workspaces", "compl-other", "docs", "x.md"), "x")

	srv := httptest.NewServer(recordHandler(map[string]string{"here": a.endpoint}, nil))
	t.Cleanup(srv.Close)
	path, err := writeConfig(t.TempDir(), `{"client":{"server":"`+srv.URL+`","probe_timeout":"30s"}}`)
	if err != nil {
		t.Fatal(err)
	}
	env := configEnv(path)

	var stdout, stderr bytes.Buffer
	code := runWithEnvironment(ctx, []string{"__complete", "workspace", "start", "-S", "here", "compl-"}, &stdout, &stderr, svc, env)
	want := "compl-other\tstopped\ncompl-rextest\trunning\n:4\n"
	if code != 0 || stdout.String() != want {
		t.Errorf("workspaces: code %d, got %q, want %q (stderr %q)", code, stdout.String(), want, stderr.String())
	}

	c := newCompleter(svc, env)
	cmd := &cobra.Command{Use: "x"}
	cmd.Flags().String("S", "", "")
	cmd.SetContext(ctx)
	if err := cmd.Flags().Set("S", "here"); err != nil {
		t.Fatal(err)
	}
	got, _ := c.Sessions("S")(cmd, nil, "compl-")
	if len(got) != 1 || !strings.HasPrefix(got[0], ws+"\t") {
		t.Errorf("sessions: got %q", got)
	}

	out, err := rexRun(a.env, "--autostart=false", "-S", a.endpoint, "ls", "--json")
	if err != nil {
		t.Fatalf("ls: %v: %s", err, out)
	}
	if strings.Contains(out, "UTENA-LS") {
		t.Errorf("UTENA-LS session left: %s", out)
	}
}
