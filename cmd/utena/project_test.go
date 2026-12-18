package main

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	countReply = `{"groups":[{"count":1,"group":"closed"},{"count":1,"group":"in_progress"},{"count":2,"group":"open"}],"total":4}`
	itemsReply = `[{"id":"a","issue_type":"task"}]`
	noneReply  = `{"groups":[],"total":0}`
	closedOnly = `{"groups":[{"count":3,"group":"closed"}],"total":3}`
)

type projectWorld struct {
	*utenaWorld
	shim *bd.Shim
	work config.Work
}

func newProjectWorld(t *testing.T, ownHost string) *projectWorld {
	t.Helper()
	return newProjectWorldWith(t, ownHost, testsupport.WorkOptions{})
}

func newProjectWorldWith(t *testing.T, ownHost string, wo testsupport.WorkOptions) *projectWorld {
	t.Helper()
	rw := newUtenaWorldWork(t, ownHost, wo)
	rw.utena.AddRepo(t, "api", "/r/api")
	rw.utena.AddRepo(t, "web", "/r/web")
	return &projectWorld{utenaWorld: rw, shim: rw.utena.Work.Shim, work: rw.utena.Work.Settings}
}

func (p *projectWorld) run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	runner := &rex.FakeRunner{}
	svc := testServicesOn(runner, &workspace.FakeFiles{}, p.client)
	code := runWithEnvironment(context.Background(), args, &stdout, &stderr, svc, p.env)
	assert.Empty(p.t, runner.Calls(), "a project command never calls rex")
	return code, stdout.String(), stderr.String()
}

// runAs runs a command as the agent ws.agent, the way an agent's pane does: through
// UTENA_WORKSPACE and UTENA_AGENT.
func (p *projectWorld) runAs(ws, agent string, args ...string) (int, string, string) {
	saved := p.env
	defer func() { p.env = saved }()
	p.env = withEnv(p.env, map[string]string{envWorkspace: ws, envAgent: agent})
	return p.run(args...)
}

// runTable runs a table entry. An entry that names an agent carries the pair "-w WS --as NAME"
// as a marker, which is run as that agent's session (UTENA_WORKSPACE and UTENA_AGENT) and not
// as flags; every other entry runs as the person.
func (p *projectWorld) runTable(args ...string) (int, string, string) {
	as := slices.Index(args, "--as")
	if as < 1 || args[as-2] != "-w" {
		return p.run(args...)
	}
	rest := slices.Concat(args[:as-2], args[as+2:])
	return p.runAs(args[as-1], args[as+1], rest...)
}

func (p *projectWorld) watchAs(ws, agent string, args ...string) *watching {
	saved := p.env
	defer func() { p.env = saved }()
	p.env = withEnv(p.env, map[string]string{envWorkspace: ws, envAgent: agent})
	return p.watch(args...)
}

func (p *projectWorld) add(host, name string, repos ...string) {
	p.t.Helper()
	_, err := p.client.AddProject(context.Background(), host, name, "", "", repos)
	require.NoError(p.t, err)
}

func (p *projectWorld) names(host string) []string {
	p.t.Helper()
	list, err := p.client.ListProjects(context.Background(), host)
	require.NoError(p.t, err)
	out := []string{}
	for _, pr := range list {
		out = append(out, pr.Name)
	}
	return out
}

func (p *projectWorld) reply(count, ready, blocked string) {
	p.shim.ReplyFor("count", count, "", 0)
	p.shim.ReplyFor("ready", ready, "", 0)
	p.shim.ReplyFor("blocked", blocked, "", 0)
}

func (p *projectWorld) prefix() []string {
	return []string{"--actor", "owner", "-C", p.work.Dir}
}

func TestProjectNew_WritesTheRowAndLinksAndCallsNoBd(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, stdout, stderr := p.run("project", "new", "alpha", "--repo", "web", "--repo", "api")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
	list, err := p.client.ListProjects(context.Background(), "host-a")
	require.NoError(t, err)
	assert.Equal(t, []api.Project{{Name: "alpha", Prefix: "alpha", Host: "host-a", Repos: []string{"api", "web"}}}, list)
	assert.Empty(t, p.shim.Calls())
	code, _, stderr = p.run("project", "new", "tools")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"alpha", "tools"}, p.names("host-a"))
	assert.Empty(t, p.names("host-b"))
}

func TestProjectNew_PrefixIsGivenByFlagOrDefaultsToTheNameAndUtenaIsUt(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	for _, args := range [][]string{{"project", "new", "9lives", "--prefix", "nl"}, {"project", "new", "utena"}, {"project", "new", "tools"}} {
		code, _, stderr := p.run(args...)
		assert.Equal(t, 0, code, stderr)
	}

	list, err := p.client.ListProjects(context.Background(), "host-a")
	require.NoError(t, err)
	got := map[string]string{}
	for _, pr := range list {
		got[pr.Name] = pr.Prefix
	}
	assert.Equal(t, map[string]string{"9lives": "nl", "utena": "ut", "tools": "tools"}, got)
}

func TestProjectNew_ANameThatIsNoPrefixGetsAnUnusedOneAndExitsZero(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	for _, name := range []string{"9lives", "web-2"} {
		code, stdout, stderr := p.run("project", "new", name)
		assert.Equal(t, 0, code, stderr)
		assert.Empty(t, stdout)
	}

	list, err := p.client.ListProjects(context.Background(), "host-a")
	require.NoError(t, err)
	got := map[string]string{}
	for _, pr := range list {
		got[pr.Name] = pr.Prefix
	}
	assert.Equal(t, map[string]string{"9lives": "p1", "web-2": "web"}, got)
}

func TestProjectNew_Refusals(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		own  string
		args []string
		code int
		msg  string
	}{
		"a taken name":    {"host-a", []string{"project", "new", "taken"}, 1, "already exists"},
		"a bad name":      {"host-a", []string{"project", "new", "Bad Name"}, 2, "NAME"},
		"an unknown repo": {"host-a", []string{"project", "new", "fresh", "--repo", "ghost"}, 3, "repo ghost is not known"},
		"no client.host":  {"", []string{"project", "new", "fresh"}, 2, "no host for the project: run utena config set host NAME"},
		"no NAME":         {"host-a", []string{"project", "new"}, 2, "NAME"},
		"a bad prefix":    {"host-a", []string{"project", "new", "fresh", "--prefix", "Fr-1"}, 2, "PREFIX"},
		"a taken prefix":  {"host-a", []string{"project", "new", "fresh", "--prefix", "taken"}, 1, "already used by project taken"},
		"ut is utena's":   {"host-a", []string{"project", "new", "fresh", "--prefix", "ut"}, 1, "reserved"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, tc.own)
			p.add("host-a", "taken")

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Equal(t, []string{"taken"}, p.names("host-a"))
			assert.Empty(t, p.shim.Calls())
		})
	}
}

func TestProjectLs_PrintsOneLinePerProjectOfThisHost(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "zeta", "web")
	p.add("host-a", "alpha", "web", "api")
	p.add("host-b", "other")
	p.reply(countReply, itemsReply, itemsReply)

	code, stdout, stderr := p.run("project", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, "NAME   OPEN  READY  BLOCKED  REPOS    BASE\nalpha  3     1      1        api,web  -\nzeta   3     1      1        web      -\n", stdout)
	var want [][]string
	for _, name := range []string{"alpha", "zeta"} {
		want = append(want,
			append(p.prefix(), "count", "-l", "project:"+name, "-t", "task", "--by-status", "--json", "--readonly"),
			append(p.prefix(), "ready", "-l", "project:"+name, "-t", "task", "--json", "--limit", "0", "--brief", "--readonly"),
			append(p.prefix(), "blocked", "-l", "project:"+name, "--json", "--readonly"))
	}
	var got [][]string
	for _, c := range p.shim.Calls() {
		got = append(got, c.Args)
	}
	assert.ElementsMatch(t, want, got)
}

func TestProjectLs_CountsFromTheThreeReplies(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		count, ready, blocked string
		want                  string
	}{
		"a closed group is not open":     {closedOnly, "[]", "[]", "NAME   OPEN  READY  BLOCKED  REPOS  BASE\nalpha  0     0      0        -      -\n"},
		"a blocked epic is not blocked":  {countReply, "[]", `[{"issue_type":"epic"}]`, "NAME   OPEN  READY  BLOCKED  REPOS  BASE\nalpha  3     0      0        -      -\n"},
		"an unknown project is zero":     {noneReply, "[]", "[]", "NAME   OPEN  READY  BLOCKED  REPOS  BASE\nalpha  0     0      0        -      -\n"},
		"a blocked task is blocked":      {countReply, "[]", `[{"issue_type":"task"},{"issue_type":"task"}]`, "NAME   OPEN  READY  BLOCKED  REPOS  BASE\nalpha  3     0      2        -      -\n"},
		"ready counts items, not groups": {countReply, `[{"issue_type":"task"},{"issue_type":"task"}]`, "[]", "NAME   OPEN  READY  BLOCKED  REPOS  BASE\nalpha  3     2      0        -      -\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.add("host-a", "alpha")
			p.reply(tc.count, tc.ready, tc.blocked)

			code, stdout, stderr := p.run("project", "ls")

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, tc.want, stdout)
		})
	}
}

func TestProjectLs_NoProjectsPrintsNothingAndCallsNoBd(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, stdout, stderr := p.run("project", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
}

type unavailableCase struct {
	name    string
	options func(t *testing.T) testsupport.WorkOptions
	setup   func(p *projectWorld)
	reason  string

	projectOnly bool
}

func (tc unavailableCase) world(t *testing.T) *projectWorld {
	t.Helper()
	var wo testsupport.WorkOptions
	if tc.options != nil {
		wo = tc.options(t)
	}
	return newProjectWorldWith(t, "host-a", wo)
}

func unavailableCases() []unavailableCase {
	return []unavailableCase{
		{name: "bd exits", projectOnly: true, setup: func(p *projectWorld) {
			replyEverySubcommand(p.shim, "", "the database is down", 1)
		}, reason: "the database is down"},
		{name: "unparsable output", projectOnly: true, setup: func(p *projectWorld) {
			replyEverySubcommand(p.shim, "garbage", "", 0)
		}, reason: "bd printed output that is not a"},
		{name: "the work database server is down", setup: func(p *projectWorld) {
			replyEverySubcommand(p.shim, "", unreachableReply, 1)
		}, reason: "the work database server is not reachable at 127.0.0.1:34567"},
		{name: "bd that never ends", options: func(t *testing.T) testsupport.WorkOptions {
			return testsupport.WorkOptions{Settings: &config.Work{Dir: t.TempDir(), SharedDir: t.TempDir(), Port: 34567, Timeout: "300ms"}}
		}, setup: func(p *projectWorld) {
			p.shim.BlockUntilKilled()
		}, reason: "deadline exceeded"},
	}
}

func TestProjectLs_WhenTheCountsCannotBeHadRowsPrintWithDashesAndExitIsFour(t *testing.T) {
	t.Parallel()
	for _, tc := range unavailableCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := tc.world(t)
			p.add("host-a", "alpha", "api")
			p.add("host-a", "tools")
			p.reply(countReply, itemsReply, itemsReply)
			tc.setup(p)

			start := time.Now()
			code, stdout, stderr := p.run("project", "ls")

			assert.Equal(t, 4, code, stderr)
			assert.Equal(t, "NAME   OPEN  READY  BLOCKED  REPOS  BASE\nalpha  -     -      -        api    -\ntools  -     -      -        -      -\n", stdout)
			assert.Contains(t, stderr, "utena: project ls: work counts unavailable: ")
			assert.Contains(t, stderr, tc.reason)
			assert.Equal(t, 1, bytes.Count([]byte(stderr), []byte("\n")), stderr)
			assert.Less(t, time.Since(start), 20*time.Second)
		})
	}
}

func TestProjectLs_AUtenaServerThatFailsPrintsNothingAndExitsFour(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.utena.Close()

	code, stdout, stderr := p.run("project", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, p.shim.Calls())
}

func TestProjectLs_NoClientHostExitsTwo(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "")

	code, stdout, stderr := p.run("project", "ls")

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "no host for the project: run utena config set host NAME")
}

func TestProjectRm_RemovesTheRowWhenOnlyClosedItemsRemain(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha", "api")
	p.add("host-a", "tools")
	p.shim.ReplyFor("count", closedOnly, "", 0)

	code, stdout, stderr := p.run("project", "rm", "alpha")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
	assert.Equal(t, []string{"tools"}, p.names("host-a"))
	calls := p.shim.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, append(p.prefix(), "count", "-l", "project:alpha", "--by-status", "--json", "--readonly"), calls[0].Args)
}

func TestProjectRm_RefusesWhileItemsAreOpenAndLeavesTheRow(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.shim.ReplyFor("count", countReply, "", 0)

	code, stdout, stderr := p.run("project", "rm", "alpha")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "project alpha still has 3 open items")
	assert.Equal(t, []string{"alpha"}, p.names("host-a"))
}

func TestProjectRm_FailsClosedWhenTheWorkCannotBeChecked(t *testing.T) {
	t.Parallel()
	for _, tc := range unavailableCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := tc.world(t)
			p.add("host-a", "alpha")
			tc.setup(p)

			code, stdout, stderr := p.run("project", "rm", "alpha")

			assert.Equal(t, 4, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "cannot check the work of project alpha: ")
			assert.Contains(t, stderr, "; nothing removed")
			assert.Contains(t, stderr, tc.reason)
			assert.Equal(t, []string{"alpha"}, p.names("host-a"))
		})
	}
}

func TestProjectRm_AnUnknownProjectExitsThreeWithoutCallingBd(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-b", "alpha")

	code, stdout, stderr := p.run("project", "rm", "alpha")

	assert.Equal(t, 3, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "project alpha is not known")
	assert.Empty(t, p.shim.Calls())
	assert.Equal(t, []string{"alpha"}, p.names("host-b"))
}

func TestProjectRm_NoClientHostExitsTwo(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "")

	code, _, stderr := p.run("project", "rm", "alpha")

	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "no host for the project")
	assert.Empty(t, p.shim.Calls())
}

func TestProject_EveryBdCallIsReadOnlyAsOwner(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.reply(closedOnly, "[]", "[]")

	for _, args := range [][]string{{"project", "ls"}, {"project", "rm", "alpha"}} {
		code, _, stderr := p.run(args...)
		require.Equal(t, 0, code, stderr)
	}

	require.NotEmpty(t, p.shim.Calls())
	for _, call := range p.shim.Calls() {
		assert.Equal(t, "--readonly", call.Args[len(call.Args)-1])
		assert.Equal(t, []string{"--actor", "owner"}, call.Args[:2])
	}
}

func TestComplete_ProjectNewRepoAndProjectRm(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.add("host-a", "tools")
	p.add("host-b", "other")

	code, stdout, stderr := complete(t, p.env, &rex.FakeRunner{}, "project", "new", "x", "--repo", "")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "api\t/r/api\nweb\t/r/web\n:4\n", stdout)
	code, stdout, _ = complete(t, p.env, &rex.FakeRunner{}, "project", "rm", "")
	assert.Equal(t, 0, code)
	assert.Equal(t, "alpha\ntools\n:4\n", stdout)
	code, stdout, _ = complete(t, p.env, &rex.FakeRunner{}, "project", "rm", "to")
	assert.Equal(t, 0, code)
	assert.Equal(t, "tools\n:4\n", stdout)
}

func replyEverySubcommand(shim *bd.Shim, stdout, stderr string, status int) {
	shim.Reply(stdout, stderr, status)
	for _, sub := range []string{"count", "show", "children", "list", "ready", "blocked", "create", "note", "label", "close", "update", "unclaim"} {
		shim.ReplyFor(sub, stdout, stderr, status)
	}
}
