package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestHostLs_JSONListsEachHostWithWhetherItAnswered(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)
	for name, endpoint := range map[string]string{"b": "unix:///b.sock", "a": "ssh://u@a", "c": "unix:///c.sock"} {
		require.Zero(t, runHost(t, utenaServer.env, &rex.FakeRunner{}, nil, "host", "add", name, endpoint, "--yes").code)
	}
	runner := &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		if args[2] == "unix:///c.sock" {
			return nil, &rex.ExitError{Status: 1, Stderr: "not running"}
		}
		return []byte("{}"), nil
	}}

	res := runHost(t, utenaServer.env, runner, nil, "host", "ls", "--json")

	assert.Equal(t, 0, res.code, res.stderr.String())
	assert.Equal(t, `{"hosts":[{"name":"a","endpoint":"ssh://u@a","reachable":true},{"name":"b","endpoint":"unix:///b.sock","reachable":true},{"name":"c","endpoint":"unix:///c.sock","reachable":false}]}`+"\n", res.stdout.String())
}

func TestHostLs_JSONOfNoHostsIsAnEmptyList(t *testing.T) {
	t.Parallel()
	utenaServer := startUtenaServer(t, nil)

	res := runHost(t, utenaServer.env, &rex.FakeRunner{}, nil, "host", "ls", "--json")

	assert.Equal(t, 0, res.code, res.stderr.String())
	assert.Equal(t, `{"hosts":[]}`+"\n", res.stdout.String())
}

func TestRepoLs_JSONIsTheListResponse(t *testing.T) {
	t.Parallel()
	_, client := utenaClient(t)

	code, stdout, stderr := runRepoOn(client, "ls", "--json")
	equal(t, 0, code, stderr)
	equal(t, `{"repos":[]}`+"\n", stdout)

	runRepoOn(client, "add", "web", "git@h:o/web.git")
	runRepoOn(client, "add", "api", "https://h/o/api.git")
	code, stdout, stderr = runRepoOn(client, "ls", "--json")

	equal(t, 0, code, stderr)
	equal(t, `{"repos":[{"name":"api","url":"https://h/o/api.git"},{"name":"web","url":"git@h:o/web.git"}]}`+"\n", stdout)
}

func TestProjectLs_JSONIsTheListResponse(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	code, stdout, stderr := p.run("project", "ls", "--json")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"projects":[]}`+"\n", stdout)

	p.add("host-a", "zeta", "web")
	p.add("host-a", "alpha", "web", "api")
	p.reply(countReply, itemsReply, itemsReply)

	code, stdout, stderr = p.run("project", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, `{"projects":[{"name":"alpha","host":"host-a","repos":["api","web"],"open":3,"ready":1,"blocked":1},{"name":"zeta","host":"host-a","repos":["web"],"open":3,"ready":1,"blocked":1}]}`+"\n", stdout)
}

func TestProjectLs_JSONWhenTheCountsCannotBeHadOmitsThemSetsWorkErrorAndExitsFour(t *testing.T) {
	t.Parallel()
	tc := unavailableCases()[0]
	p := tc.world(t)
	p.add("host-a", "alpha", "api")
	p.add("host-a", "tools")
	p.reply(countReply, itemsReply, itemsReply)
	tc.setup(p)

	code, stdout, stderr := p.run("project", "ls", "--json")

	assert.Equal(t, 4, code, stderr)
	assert.Contains(t, stderr, "utena: project ls: work counts unavailable: ")
	assert.Equal(t, 1, strings.Count(stdout, "\n"))
	var got struct {
		Projects  []map[string]any `json:"projects"`
		WorkError string           `json:"work_error"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	assert.Contains(t, got.WorkError, tc.reason)
	require.Len(t, got.Projects, 2)
	for _, project := range got.Projects {
		assert.NotContains(t, project, "open")
		assert.NotContains(t, project, "ready")
		assert.NotContains(t, project, "blocked")
	}
	assert.Equal(t, []any{}, got.Projects[1]["repos"])
}

func TestWorkspaceLs_JSONIsTheListUnderWorkspaces(t *testing.T) {
	t.Parallel()
	rw := lsWorld(t)
	runner := lsRunner(map[string]string{
		"hostA":            `{"sessions":[{"session_id":"s1","label":"gamma"}]}`,
		"unix:///x/r.sock": `{"sessions":[{"session_id":"s2","label":"other"}]}`,
	})

	code, stdout, stderr := lsIn(t, rw, runner, "--json")

	equal(t, 0, code, stderr)
	equal(t, "", stderr)
	equal(t, `{"workspaces":[{"name":"alpha","host":"host-a","state":"stopped"},{"name":"beta","host":"sock","state":"stopped"},{"name":"gamma","host":"host-a","state":"running"}]}`+"\n", stdout)
}

func TestWorkspaceLs_JSONOfNoWorkspacesIsAnEmptyList(t *testing.T) {
	t.Parallel()
	rw := newUtenaWorld(t, "h")

	code, stdout, stderr := lsIn(t, rw, lsRunner(nil), "--json")

	equal(t, 0, code, stderr)
	equal(t, `{"workspaces":[]}`+"\n", stdout)
}

func TestWorkspaceLs_JSONWithAFailingHostKeepsTheEntriesOnStdoutAndExitsFour(t *testing.T) {
	t.Parallel()
	rw := lsWorld(t)
	runner := lsRunner(map[string]string{"unix:///x/r.sock": `{"sessions":[{"session_id":"s2","label":"beta"}]}`}, "hostA")

	code, stdout, stderr := lsIn(t, rw, runner, "--json")

	equal(t, 4, code)
	equal(t, `{"workspaces":[{"name":"alpha","host":"host-a","state":"unknown"},{"name":"beta","host":"sock","state":"running"},{"name":"gamma","host":"host-a","state":"unknown"}]}`+"\n", stdout)
	if !strings.HasPrefix(stderr, "utena: host host-a: list: ") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestAgentLs_JSONHasATaskListPerAgent(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a", "ab", "c")
	c.shim.ReplyFor("list", briefList(
		heldItem("ut-1.2", "demo.a"), heldItem("ut-1.10", "demo.a"), heldItem("ut-1.3", "demo.ab"),
	), "", 0)

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"agents":[{"name":"a","kind":"claude","state":"stopped","tasks":["ut-1.10","ut-1.2"]},{"name":"ab","kind":"claude","state":"stopped","tasks":["ut-1.3"]},{"name":"c","kind":"claude","state":"stopped","tasks":[]}]}`+"\n", stdout)
}

func TestAgentLs_JSONOfNoAgentsIsAnEmptyList(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"agents":[]}`+"\n", stdout)
}

func TestAgentLs_JSONWhenTheWorkDatabaseCannotBeReadHasNullTasks(t *testing.T) {
	c := newClaimsWorld(t, "host-a", "host-a")
	c.agents("a1")
	c.doltDown()

	code, stdout, stderr := c.run(plainRunner(), "agent", "ls", "-w", "demo", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"agents":[{"name":"a1","kind":"claude","state":"stopped","tasks":null}]}`+"\n", stdout)
	assert.Contains(t, stderr, "the work database was not read: ")
}

func TestPaneLs_JSONIsTheListUnderPanes(t *testing.T) {
	t.Parallel()
	w := newPaneWorld()
	w.blocks = `{"blocks":[` + strings.Join([]string{
		blockJSON("block:a", "p1", terminal),
		blockJSON("block:note", "notes", "com.superlogical.note"),
		blockJSON("block:d", "quiet", terminal),
	}, ",") + `]}`
	w.status["block:a"] = statusReply(recordJSON("", "working", "", ""))
	w.status["block:d"] = statusReply()

	code, stdout, stderr := paneCLI(t, w.runner(), "ls", "-w", "demo", "--json")

	equal(t, 0, code, stderr)
	equal(t, `{"panes":[{"label":"p1","state":"working"},{"label":"quiet","state":"-"}]}`+"\n", stdout)
}

func TestPaneLs_JSONOfNoPanesIsAnEmptyList(t *testing.T) {
	t.Parallel()
	w := newPaneWorld()
	w.blocks = `{"blocks":[]}`

	code, stdout, stderr := paneCLI(t, w.runner(), "ls", "-w", "demo", "--json")

	equal(t, 0, code, stderr)
	equal(t, `{"panes":[]}`+"\n", stdout)
}
