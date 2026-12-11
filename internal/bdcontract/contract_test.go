package bdcontract_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
)

const contractEnv = "UTENA_CONTRACT"

type rig struct {
	t    *testing.T
	cli  *bd.Exec
	api  *bd.API
	work config.Work
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func waitFor(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s did not become ready", what)
}

func background(t *testing.T, dir string, env []string, name string, args ...string) {
	t.Helper()
	var log bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = &log, &log
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("%s: %s", filepath.Base(name), log.String())
		}
	})
}

func newRig(t *testing.T) *rig {
	t.Helper()
	if os.Getenv(contractEnv) == "" {
		t.Skip("the contract test runs real bd and dolt: use task test:contract")
	}
	bdPath, err := exec.LookPath("bd")
	require.NoError(t, err, "task test:contract needs bd on the PATH")
	doltPath, err := exec.LookPath("dolt")
	require.NoError(t, err, "task test:contract needs dolt on the PATH")
	base := t.TempDir()
	home := filepath.Join(base, "home")
	require.NoError(t, os.MkdirAll(home, 0o700))
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home}
	for _, kv := range [][]string{{"user.name", "contract"}, {"user.email", "contract@example.com"}} {
		cmd := exec.Command(doltPath, "config", "--global", "--add", kv[0], kv[1])
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	doltDir := filepath.Join(base, "dolt")
	require.NoError(t, os.MkdirAll(doltDir, 0o700))
	port := freePort(t)
	background(t, doltDir, env, doltPath, "sql-server", "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	dial := func(ctx context.Context, addr string) error {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			return err
		}
		return conn.Close()
	}
	waitFor(t, "dolt", func() bool {
		return dial(context.Background(), net.JoinHostPort("127.0.0.1", strconv.Itoa(port))) == nil
	})

	w := config.Work{
		Dir: filepath.Join(base, "work"), SharedDir: filepath.Join(base, "shared"), Host: "127.0.0.1", Port: port,
		ServeAddr: net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort(t))), Timeout: "60s", InitTimeout: "2m",
	}
	reapProxies(t, base, w.SharedDir)
	cli, err := bd.NewExec(bdPath, w, env, dial)
	require.NoError(t, err)
	require.NoError(t, cli.Prepare(context.Background()))
	require.NoError(t, config.EnsureWorkToken(w.Dir))
	background(t, w.Dir, cli.Env(), bdPath, "serve", "--addr", w.ServeAddr, "--auth-token-file", config.WorkTokenPath(w.Dir))
	waitFor(t, "bd serve", func() bool {
		resp, err := http.Get("http://" + w.ServeAddr + "/healthz")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
	api, err := bd.NewAPI(w, nil)
	require.NoError(t, err)
	return &rig{t: t, cli: cli, api: api, work: w}
}

func (r *rig) cliRun(who string, args ...string) (string, error) {
	r.t.Helper()
	out, err := r.cli.Run(context.Background(), who, args)
	return string(out), err
}

func (r *rig) apiRun(who string, args ...string) (string, error) {
	r.t.Helper()
	out, err := r.api.Run(context.Background(), who, args)
	return string(out), err
}

func (r *rig) must(run func(string, ...string) (string, error), who string, args ...string) string {
	r.t.Helper()
	out, err := run(who, args...)
	require.NoError(r.t, err, args)
	return out
}

func (r *rig) newID(run func(string, ...string) (string, error), who string, args ...string) string {
	r.t.Helper()
	return strings.TrimSpace(r.must(run, who, append(args, "--silent")...))
}

func decode(t *testing.T, raw string) any {
	t.Helper()
	var v any
	require.NoError(t, json.Unmarshal([]byte(raw), &v), raw)
	return v
}

func (r *rig) same(args ...string) {
	r.t.Helper()
	full := append(slices.Clone(args), "--readonly")
	want := r.must(r.cliRun, "owner", full...)
	got := r.must(r.apiRun, "owner", full...)
	assert.Equal(r.t, decode(r.t, want), decode(r.t, got), "%v", args)
}

func idsOf(t *testing.T, raw string) []string {
	t.Helper()
	var items []struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(raw), &items), raw)
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	sort.Strings(ids)
	return ids
}

func (r *rig) sameIDs(args ...string) []string {
	r.t.Helper()
	full := append(slices.Clone(args), "--readonly")
	want := idsOf(r.t, r.must(r.cliRun, "owner", full...))
	got := idsOf(r.t, r.must(r.apiRun, "owner", full...))
	assert.Equal(r.t, want, got, "%v", args)
	return got
}

type shape struct {
	Title, Status, Type, Assignee, Notes, CloseReason string
	Priority                                          float64
	Labels, After                                     []string
	Parent                                            string
	Metadata                                          map[string]any
}

func (r *rig) shapeOf(id string) shape {
	r.t.Helper()
	var items []struct {
		Title        string         `json:"title"`
		Status       string         `json:"status"`
		Type         string         `json:"issue_type"`
		Assignee     string         `json:"assignee"`
		Notes        string         `json:"notes"`
		CloseReason  string         `json:"close_reason"`
		Priority     float64        `json:"priority"`
		Labels       []string       `json:"labels"`
		Parent       string         `json:"parent"`
		Metadata     map[string]any `json:"metadata"`
		Dependencies []struct {
			ID   string `json:"id"`
			Type string `json:"dependency_type"`
		} `json:"dependencies"`
	}
	require.NoError(r.t, json.Unmarshal([]byte(r.must(r.cliRun, "owner", "show", id, "--json", "--readonly")), &items))
	require.Len(r.t, items, 1)
	it := items[0]
	s := shape{Title: it.Title, Status: it.Status, Type: it.Type, Assignee: it.Assignee, Notes: it.Notes, CloseReason: it.CloseReason, Priority: it.Priority, Labels: it.Labels, Parent: it.Parent, Metadata: it.Metadata}
	for _, d := range it.Dependencies {
		if d.Type == "blocks" {
			s.After = append(s.After, d.ID)
		}
	}
	sort.Strings(s.Labels)
	sort.Strings(s.After)
	return s
}

func TestContract_EveryReadReturnsWhatTheCLIPrintsOnTheSameData(t *testing.T) {
	r := newRig(t)
	epic := r.newID(r.cliRun, "owner", "create", "--title=Goal", "-t", "epic", "-l", "project:demo")
	t1 := r.newID(r.cliRun, "owner", "create", "--title=First", "-t", "task", "--parent", epic, "-l", "project:demo,alpha")
	t2 := r.newID(r.cliRun, "owner", "create", "--title=Second", "-t", "task", "--parent", epic, "--deps", t1, "-l", "project:demo")
	t3 := r.newID(r.cliRun, "owner", "create", "--title=Third", "-t", "task", "--parent", epic, "-l", "project:demo,alpha,beta", "--description=desc", "--design=des", "--acceptance=acc")
	other := r.newID(r.cliRun, "owner", "create", "--title=Elsewhere", "-t", "epic", "-l", "project:other")
	r.must(r.cliRun, "owner", "note", t3, "--", "a note")
	r.must(r.cliRun, "w.a", "update", t1, "--claim")
	gate := r.must(r.cliRun, "owner", "gate", "create", "--type", "human", "--blocks", t2, "--title=review", "--await-id=LINK", "--json")
	closed := r.newID(r.cliRun, "owner", "create", "--title=Done", "-t", "task", "--parent", epic, "-l", "project:demo")
	r.must(r.cliRun, "owner", "close", closed, "--reason=finished")
	require.Contains(t, gate, "LINK")

	reads := [][]string{
		{"list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked"},
		{"list", "--json", "--limit", "100"},
		{"list", "--json", "--limit", "0", "-l", "project:demo"},
		{"list", "--json", "--limit", "0", "-l", "project:demo", "--all"},
		{"list", "--json", "--limit", "0", "-l", "project:demo", "-l", "alpha"},
		{"list", "--json", "--limit", "100", "--assignee", "w.a", "-l", "project:demo"},
		{"list", "-l", "project:demo", "--status", "in_progress", "--json", "--limit", "0", "--brief"},
		{"list", "--status", "in_progress", "--json", "--limit", "0", "--brief"},
		{"list", "--status", "in_progress", "--assignee", "w.a", "--json", "--limit", "0", "--brief"},
		{"list", "-l", "alpha", "--json", "--limit", "0", "--brief"},
		{"list", "-l", "project:demo", "--json", "--limit", "0", "--brief"},
		{"show", t1, "--json"},
		{"show", t3, "--json"},
		{"show", t1, t2, t3, "--json"},
		{"show", t1, "ut-nothere", "--json"},
		{"children", epic, "--json"},
		{"ready", "--json", "--limit", "100", "-t", "task"},
		{"ready", "--json", "--limit", "100", "-t", "task", "-l", "project:demo"},
		{"ready", "--parent", epic, "-t", "task", "--json", "--limit", "100", "-l", "alpha"},
		{"ready", "-l", "project:demo", "-t", "task", "--json", "--limit", "0", "--brief"},
	}
	for _, args := range reads {
		r.same(args...)
	}
	_ = other

	for _, args := range [][]string{
		{"count", "-l", "project:demo", "-t", "task", "--by-status", "--json", "--readonly"},
		{"count", "-l", "project:demo", "--by-status", "--json", "--readonly"},
	} {
		want := decode(t, r.must(r.cliRun, "owner", args...)).(map[string]any)
		got := decode(t, r.must(r.apiRun, "owner", args...)).(map[string]any)
		assert.Equal(t, want["total"], got["total"], args)
		assert.ElementsMatch(t, want["groups"], got["groups"], args)
		assert.Equal(t, want["schema_version"], got["schema_version"], args)
	}

	for _, args := range [][]string{{"show", "ut-nothere", "--json", "--readonly"}, {"show", "ut-nothere", "ut-nope", "--json", "--readonly"}} {
		_, cliErr := r.cliRun("owner", args...)
		_, apiErr := r.apiRun("owner", args...)
		var c, a *bd.ExitError
		require.ErrorAs(t, cliErr, &c)
		require.ErrorAs(t, apiErr, &a)
		assert.Equal(t, c.Status, a.Status)
		assert.True(t, strings.Contains(a.Stderr, "not found") || strings.Contains(a.Stderr, "no issue found"), a.Stderr)
	}
}

func TestContract_BlockedMatchesTheCLIInEveryState(t *testing.T) {
	r := newRig(t)
	goal := r.newID(r.cliRun, "owner", "create", "--title=Goal", "-t", "epic", "-l", "project:blk")
	b1 := r.newID(r.cliRun, "owner", "create", "--title=One", "-t", "task", "--parent", goal, "-l", "project:blk")
	b2 := r.newID(r.cliRun, "owner", "create", "--title=Two", "-t", "task", "--parent", goal, "--deps", b1, "-l", "project:blk")
	b3 := r.newID(r.cliRun, "owner", "create", "--title=Three", "-t", "task", "--parent", goal, "-l", "project:blk")
	g := func(blocks string) string {
		out := r.must(r.cliRun, "owner", "gate", "create", "--type", "human", "--blocks", blocks, "--title=wait", "--json")
		var made struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal([]byte(out), &made))
		return made.ID
	}
	gate3 := g(b3)
	r.must(r.cliRun, "owner", "label", "add", b2, "extra")
	blocked := func() []string {
		r.sameIDs("blocked", "-l", "project:blk", "-l", "extra", "--json")
		return r.sameIDs("blocked", "-l", "project:blk", "--json")
	}

	assert.Equal(t, []string{b2, b3}, sortedCopy(blocked()), "a task waiting on an open task, and one behind a gate")
	r.must(r.cliRun, "w.a", "update", b1, "--claim")
	blocked()
	r.must(r.cliRun, "w.a", "close", b1)
	assert.Equal(t, []string{b3}, blocked(), "the blocker is closed")
	r.must(r.cliRun, "owner", "close", gate3)
	assert.Empty(t, blocked(), "the gate is closed")
	goalGate := g(goal)
	assert.NotEmpty(t, blocked(), "a gate on the goal blocks its open tasks")
	r.must(r.cliRun, "owner", "close", goalGate)
	assert.Empty(t, blocked(), "the goal's gate is closed")
	r.must(r.cliRun, "owner", "dep", "add", b3, b2)
	assert.Equal(t, []string{b3}, blocked())
	blocked()
	r.sameIDs("blocked", "--json")
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return out
}

func TestContract_EveryWriteLeavesWhatTheCLIWouldHaveLeft(t *testing.T) {
	r := newRig(t)
	cliEpic := r.newID(r.cliRun, "owner", "create", "--title=Goal", "-t", "epic", "-l", "project:demo")
	apiEpic := r.newID(r.apiRun, "owner", "create", "--title=Goal", "-t", "epic", "-l", "project:demo")
	assert.Equal(t, r.shapeOf(cliEpic).withoutCreator(), r.shapeOf(apiEpic).withoutCreator())
	assert.Equal(t, "owner", r.shapeOf(apiEpic).Metadata["creator"])

	parent := cliEpic
	dep := r.newID(r.cliRun, "owner", "create", "--title=Dep", "-t", "task", "--parent", parent, "-l", "project:demo")
	cliTask := r.newID(r.cliRun, "owner", "create", "--title=Task", "-t", "task", "--parent", parent, "--deps", dep, "-l", "project:demo,alpha,beta")
	apiTask := r.newID(r.apiRun, "owner", "create", "--title=Task", "-t", "task", "--parent", parent, "--deps", dep, "-l", "project:demo,alpha,beta")
	assert.Equal(t, r.shapeOf(cliTask).withoutCreator(), r.shapeOf(apiTask).withoutCreator())

	extra := r.newID(r.cliRun, "owner", "create", "--title=Extra", "-t", "task", "--parent", parent, "-l", "project:demo")
	for _, id := range []string{cliTask, apiTask} {
		run := r.cliRun
		if id == apiTask {
			run = r.apiRun
		}
		r.must(run, "owner", "note", id, "--", "first")
		r.must(run, "owner", "note", id, "--", "-second")
		r.must(run, "owner", "update", id, "--notes=first\nedited")
		r.must(run, "owner", "update", id, "--notes=")
		r.must(run, "owner", "note", id, "--", "again")
		r.must(run, "owner", "label", "add", id, "gamma,delta")
		r.must(run, "owner", "label", "remove", id, "alpha")
		r.must(run, "owner", "update", id, "--title=Renamed")
		r.must(run, "w.a", "update", id, "--claim")
		assert.Equal(t, "w.a", r.shapeOf(id).Assignee)
		r.must(run, "w.a", "unclaim", id)
		r.must(run, "owner", "dep", "add", id, extra)
		r.must(run, "owner", "dep", "rm", id, extra)
	}
	assert.Equal(t, r.shapeOf(cliTask).withoutCreator(), r.shapeOf(apiTask).withoutCreator())
	assert.Equal(t, "again", r.shapeOf(apiTask).Notes)

	for _, run := range []func(string, ...string) (string, error){r.cliRun, r.apiRun} {
		r.must(run, "w.a", "update", dep, "--claim")
		_, err := run("w.b", "update", dep, "--claim")
		var exitErr *bd.ExitError
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 1, exitErr.Status)
		_, err = run("w.b", "unclaim", dep)
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, 1, exitErr.Status)
		r.must(run, "w.a", "unclaim", dep)
		_, err = run("owner", "dep", "add", dep, "ut-nothere")
		require.ErrorAs(t, err, &exitErr)
		assert.Contains(t, exitErr.Stderr, "no issue found", "a dependency on nothing")
		_, err = run("owner", "update", "ut-nothere", "--title=x")
		require.ErrorAs(t, err, &exitErr)
		assert.True(t, strings.Contains(exitErr.Stderr, "not found") || strings.Contains(exitErr.Stderr, "no issue found"), exitErr.Stderr)
	}

	gateOwner := r.newID(r.cliRun, "owner", "create", "--title=Has gate", "-t", "task", "--parent", parent, "-l", "project:demo")
	gateOut := r.must(r.apiRun, "owner", "gate", "create", "--type", "human", "--blocks", gateOwner, "--title=review", "--await-id=https://example.test/1", "--json")
	var gate struct {
		ID       string         `json:"id"`
		Type     string         `json:"issue_type"`
		Metadata map[string]any `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal([]byte(gateOut), &gate))
	assert.Equal(t, "gate", gate.Type)
	assert.Equal(t, "https://example.test/1", gate.Metadata["await_id"])
	assert.Equal(t, "human", gate.Metadata["await_type"])
	assert.Contains(t, r.sameIDs("blocked", "-l", "project:demo", "--json"), gateOwner)
	_, err := r.apiRun("owner", "close", gateOwner)
	var exitErr *bd.ExitError
	require.ErrorAs(t, err, &exitErr, "a task with an open gate does not close without force")
	assert.Equal(t, 1, exitErr.Status)
	r.must(r.apiRun, "owner", "close", gateOwner, "--force", "--reason=forced")
	assert.Equal(t, "forced", r.shapeOf(gateOwner).CloseReason)
	r.must(r.apiRun, "owner", "close", gateOwner)

	open := r.newID(r.cliRun, "owner", "create", "--title=Child", "-t", "task", "--parent", cliEpic, "-l", "project:demo")
	_, err = r.apiRun("owner", "close", cliEpic)
	require.ErrorAs(t, err, &exitErr, "a goal with open tasks")
	_, err = r.cliRun("owner", "close", cliEpic)
	require.ErrorAs(t, err, &exitErr)
	_ = open
}

func TestContract_AGateTakesMetadataAndClosesTheSameWayThroughTheAPIAndTheCLI(t *testing.T) {
	r := newRig(t)
	epic := r.newID(r.cliRun, "owner", "create", "--title=Goal", "-t", "epic", "-l", "project:demo")
	answer := `{"reply":{"answer":"approve","text":"looks right","by":"owner"}}`
	var ids []string
	for _, run := range []func(string, ...string) (string, error){r.cliRun, r.apiRun} {
		task := r.newID(run, "owner", "create", "--title=Task", "-t", "task", "--parent", epic, "-l", "project:demo")
		out := r.must(run, "owner", "gate", "create", "--type", "human", "--blocks", task, "--title=asked", "--await-id=https://example.test/1", "--json")
		var gate struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal([]byte(out), &gate))
		r.must(run, "owner", "label", "add", gate.ID, "asked")
		r.must(run, "owner", "update", gate.ID, "--metadata", `{"earlier":"kept"}`)
		r.must(run, "owner", "update", gate.ID, "--metadata", answer)
		r.must(run, "owner", "close", gate.ID, "--reason=approve: looks right")
		ids = append(ids, gate.ID)
		_, err := run("owner", "update", gate.ID, "--metadata", "not json")
		require.Error(t, err)
	}
	cli, api := r.shapeOf(ids[0]).withoutCreator().withoutAwait(), r.shapeOf(ids[1]).withoutCreator().withoutAwait()
	assert.Equal(t, cli, api)
	assert.Equal(t, "closed", api.Status)
	assert.Equal(t, "approve: looks right", api.CloseReason)
	assert.Equal(t, map[string]any{"answer": "approve", "text": "looks right", "by": "owner"}, api.Metadata["reply"])
	assert.Equal(t, "https://example.test/1", r.shapeOf(ids[1]).Metadata["await_id"], "the gate's own fields survive an answer")
	for _, id := range ids {
		r.same("show", id, "--json", "--readonly")
		assert.Contains(t, r.sameIDs("list", "-l", "asked", "--status", "closed", "--include-gates", "--json"), id)
	}
}

func (s shape) withoutAwait() shape {
	meta := map[string]any{}
	for k, v := range s.Metadata {
		if k != "await_id" && k != "await_type" {
			meta[k] = v
		}
	}
	s.Metadata = meta
	return s
}

func (s shape) withoutCreator() shape {
	meta := map[string]any{}
	for k, v := range s.Metadata {
		if k != "creator" {
			meta[k] = v
		}
	}
	s.Metadata = meta
	return s
}

func TestContract_ATaskOfAGoalThatWaitsIsBlockedNotReadyUntilTheAwaitedItemCloses(t *testing.T) {
	r := newRig(t)
	first := r.newID(r.cliRun, "owner", "create", "--title=First", "-t", "epic", "-l", "project:demo")
	second := r.newID(r.cliRun, "owner", "create", "--title=Second", "-t", "epic", "-l", "project:demo", "--deps", first)
	child := r.newID(r.cliRun, "owner", "create", "--title=Child", "-t", "task", "--parent", second, "-l", "project:demo")
	ready := []string{"ready", "--parent", second, "-t", "task", "--json"}

	assert.NotContains(t, idsOf(t, r.must(r.apiRun, "owner", ready...)), child)
	blocked := idsOf(t, r.must(r.apiRun, "owner", "blocked", "--json"))
	assert.Contains(t, blocked, child)
	assert.Contains(t, blocked, second)

	r.must(r.cliRun, "owner", "close", first)

	assert.Contains(t, idsOf(t, r.must(r.apiRun, "owner", ready...)), child)
}

func TestContract_TheScopedClaimTakesTheNextReadyTaskAndNothingWhenNoneIsLeft(t *testing.T) {
	r := newRig(t)
	goal := r.newID(r.cliRun, "owner", "create", "--title=Goal", "-t", "epic", "-l", "project:demo")
	elsewhere := r.newID(r.cliRun, "owner", "create", "--title=Elsewhere", "-t", "epic", "-l", "project:other")
	a := r.newID(r.cliRun, "owner", "create", "--title=A", "-t", "task", "--parent", goal, "-l", "project:demo,x")
	b := r.newID(r.cliRun, "owner", "create", "--title=B", "-t", "task", "--parent", goal, "-l", "project:demo,x")
	r.newID(r.cliRun, "owner", "create", "--title=Unlabelled", "-t", "task", "--parent", goal, "-l", "project:demo")
	r.newID(r.cliRun, "owner", "create", "--title=Foreign", "-t", "task", "--parent", elsewhere, "-l", "project:other,x")
	take := []string{"ready", "--parent", goal, "-t", "task", "-l", "x", "--claim", "--json", "--limit", "1"}

	claimed := map[string]bool{}
	for _, who := range []string{"w.a", "w.b"} {
		got := idsOf(t, r.must(r.apiRun, who, take...))
		require.Len(t, got, 1)
		claimed[got[0]] = true
		assert.Equal(t, who, r.shapeOf(got[0]).Assignee)
		assert.Equal(t, "in_progress", r.shapeOf(got[0]).Status)
	}
	assert.Equal(t, map[string]bool{a: true, b: true}, claimed)
	assert.Equal(t, "[]", strings.TrimSpace(r.must(r.apiRun, "w.c", take...)))

	var full []map[string]any
	r.must(r.cliRun, "w.a", "unclaim", a)
	require.NoError(t, json.Unmarshal([]byte(r.must(r.apiRun, "w.c", take...)), &full))
	require.Len(t, full, 1)
	assert.NotEmpty(t, full[0]["labels"], "the answer is the whole item, not the claim's short one")
	assert.Equal(t, goal, full[0]["parent"])
}

func TestContract_TheContextAndTheReadinessProbeAnswerAndAWrongTokenIsRefused(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.api.Ready(context.Background()))
	r.must(r.apiRun, "owner", "list", "--json", "--limit", "1")

	require.NoError(t, os.WriteFile(config.WorkTokenPath(r.work.Dir), []byte(strings.Repeat("0", 64)+"\n"), 0o600))
	_, err := r.apiRun("owner", "list", "--json", "--limit", "1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refused the token")
	assert.False(t, errors.Is(err, bd.ErrServerDown))
}

// bd leaves a db-proxy-child running for every project it served and never stops it (plan evidence E9), so
// the rig stops the ones whose root is its own shared directory, by an anchored, escaped pattern. The
// directory must be inside the test's temporary directory, or the pattern could match someone else's.
func reapProxies(t *testing.T, base, shared string) {
	t.Helper()
	require.True(t, filepath.IsAbs(shared) && strings.HasPrefix(shared, base+string(filepath.Separator)), "the rig's shared directory %q is not inside %q", shared, base)
	t.Cleanup(func() {
		roots := []string{regexp.QuoteMeta(filepath.Join(shared, "dolt"))}
		if real, err := filepath.EvalSymlinks(shared); err == nil && real != shared {
			roots = append(roots, regexp.QuoteMeta(filepath.Join(real, "dolt")))
		}
		_ = exec.Command("pkill", "-f", "db-proxy-child --root ("+strings.Join(roots, "|")+") ").Run()
	})
}

func TestContract_AWorkDirectoryWithBeadsAndNoGitRepositoryServesAfterPrepare(t *testing.T) {
	r := newRig(t)
	bdPath, err := exec.LookPath("bd")
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(filepath.Join(r.work.Dir, ".git")))
	require.FileExists(t, filepath.Join(r.work.Dir, ".beads", "metadata.json"))
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort(t)))
	serve := func() *exec.Cmd {
		return exec.Command(bdPath, "serve", "--addr", addr, "--auth-token-file", config.WorkTokenPath(r.work.Dir))
	}

	before := serve()
	before.Dir, before.Env = r.work.Dir, r.cli.Env()
	out, err := before.CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(out), "not a git repository")

	require.NoError(t, r.cli.Prepare(context.Background()))
	require.DirExists(t, filepath.Join(r.work.Dir, ".git"))
	background(t, r.work.Dir, r.cli.Env(), bdPath, "serve", "--addr", addr, "--auth-token-file", config.WorkTokenPath(r.work.Dir))
	token, err := os.ReadFile(config.WorkTokenPath(r.work.Dir))
	require.NoError(t, err)
	waitFor(t, "bd serve", func() bool {
		req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/v0/beads/context", nil)
		if err != nil {
			return false
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
}

// TestContract_DescriptionAndAcceptanceRoundTrip pins the bd keys and flags behind work new --description and
// --acceptance and work edit: internal/work reads "description" and "acceptance_criteria" from show --json.
func TestContract_DescriptionAndAcceptanceRoundTrip(t *testing.T) {
	r := newRig(t)
	const description = "The need.\nSecond line: - dash\n\nAfter a blank line."
	const acceptance = "Done when x.\n- and y"
	texts := func(id string) (map[string]any, bool) {
		var items []map[string]any
		require.NoError(t, json.Unmarshal([]byte(r.must(r.cliRun, "owner", "show", id, "--json", "--readonly")), &items))
		require.Len(t, items, 1)
		return items[0], true
	}
	goal := r.newID(r.cliRun, "owner", "create", "--title=Goal", "-t", "epic", "-l", "project:demo")
	for name, run := range map[string]func(string, ...string) (string, error){"cli": r.cliRun, "api": r.apiRun} {
		bare := r.newID(run, "owner", "create", "--title=Bare "+name, "-t", "task", "--parent", goal, "-l", "project:demo")
		it, _ := texts(bare)
		assert.NotContains(t, it, "description", name)
		assert.NotContains(t, it, "acceptance_criteria", name)

		both := r.newID(run, "owner", "create", "--title=Both "+name, "-t", "task", "--parent", goal, "-l", "project:demo", "--description="+description, "--acceptance="+acceptance)
		it, _ = texts(both)
		assert.Equal(t, description, it["description"], name)
		assert.Equal(t, acceptance, it["acceptance_criteria"], name)

		r.must(run, "owner", "update", both, "--description=- replaced\nsecond", "--acceptance=- new criteria")
		it, _ = texts(both)
		assert.Equal(t, "- replaced\nsecond", it["description"], name)
		assert.Equal(t, "- new criteria", it["acceptance_criteria"], name)

		r.must(run, "owner", "update", both, "--acceptance=only this")
		it, _ = texts(both)
		assert.Equal(t, "- replaced\nsecond", it["description"], name, "an update of one text leaves the other")
		assert.Equal(t, "only this", it["acceptance_criteria"], name)

		goalOnly := r.newID(run, "owner", "create", "--title=Goal "+name, "-t", "epic", "-l", "project:demo", "--acceptance="+acceptance)
		it, _ = texts(goalOnly)
		assert.Equal(t, acceptance, it["acceptance_criteria"], name)
		assert.NotContains(t, it, "description", name)
	}
}
