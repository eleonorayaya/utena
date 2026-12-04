package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/work"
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
	shim   *bd.Shim
	source workSource
	work   config.Work
}

func newProjectWorld(t *testing.T, ownHost string) *projectWorld {
	t.Helper()
	rw := newUtenaWorld(t, ownHost)
	rw.utena.AddRepo(t, "api", "/r/api")
	rw.utena.AddRepo(t, "web", "/r/web")
	shim := bd.NewShim(t)
	w := config.Work{Dir: t.TempDir(), SharedDir: t.TempDir(), Port: 34567, Timeout: "5s"}
	source := func() (*work.Client, error) {
		return buildWorkClient(shim.Path(), w, []string{"PATH=" + os.Getenv("PATH")})
	}
	return &projectWorld{utenaWorld: rw, shim: shim, source: source, work: w}
}

func (p *projectWorld) run(src workSource, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	runner := &rex.FakeRunner{}
	svc := testServicesOn(runner, &workspace.FakeFiles{}, p.client)
	svc.work = src
	code := runWithEnvironment(context.Background(), args, &stdout, &stderr, svc, p.env)
	assert.Empty(p.t, runner.Calls(), "a project command never calls rex")
	return code, stdout.String(), stderr.String()
}

func (p *projectWorld) add(host, name string, repos ...string) {
	p.t.Helper()
	_, err := p.client.AddProject(context.Background(), host, name, repos)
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

	code, stdout, stderr := p.run(p.source, "project", "new", "alpha", "--repo", "web", "--repo", "api")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
	list, err := p.client.ListProjects(context.Background(), "host-a")
	require.NoError(t, err)
	assert.Equal(t, []api.Project{{Name: "alpha", Host: "host-a", Repos: []string{"api", "web"}}}, list)
	assert.Empty(t, p.shim.Calls())
	code, _, stderr = p.run(nil, "project", "new", "tools")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{"alpha", "tools"}, p.names("host-a"))
	assert.Empty(t, p.names("host-b"))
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
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, tc.own)
			p.add("host-a", "taken")

			code, stdout, stderr := p.run(p.source, tc.args...)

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

	code, stdout, stderr := p.run(p.source, "project", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, "alpha\t3\t1\t1\tapi,web\nzeta\t3\t1\t1\tweb\n", stdout)
	calls := p.shim.Calls()
	require.Len(t, calls, 6)
	for i, name := range []string{"alpha", "zeta"} {
		base := i * 3
		assert.Equal(t, append(p.prefix(), "count", "-l", "project:"+name, "-t", "task", "--by-status", "--json", "--readonly"), calls[base].Args)
		assert.Equal(t, append(p.prefix(), "ready", "-l", "project:"+name, "-t", "task", "--json", "--limit", "0", "--brief", "--readonly"), calls[base+1].Args)
		assert.Equal(t, append(p.prefix(), "blocked", "-l", "project:"+name, "--json", "--readonly"), calls[base+2].Args)
	}
}

func TestProjectLs_CountsFromTheThreeReplies(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		count, ready, blocked string
		want                  string
	}{
		"a closed group is not open":     {closedOnly, "[]", "[]", "alpha\t0\t0\t0\t\n"},
		"a blocked epic is not blocked":  {countReply, "[]", `[{"issue_type":"epic"}]`, "alpha\t3\t0\t0\t\n"},
		"an unknown project is zero":     {noneReply, "[]", "[]", "alpha\t0\t0\t0\t\n"},
		"a blocked task is blocked":      {countReply, "[]", `[{"issue_type":"task"},{"issue_type":"task"}]`, "alpha\t3\t0\t2\t\n"},
		"ready counts items, not groups": {countReply, `[{"issue_type":"task"},{"issue_type":"task"}]`, "[]", "alpha\t3\t2\t0\t\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.add("host-a", "alpha")
			p.reply(tc.count, tc.ready, tc.blocked)

			code, stdout, stderr := p.run(p.source, "project", "ls")

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, tc.want, stdout)
		})
	}
}

func TestProjectLs_NoProjectsPrintsNothingAndCallsNoBd(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, stdout, stderr := p.run(nil, "project", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
}

type unavailableCase struct {
	name   string
	setup  func(p *projectWorld) workSource
	reason string
}

func unavailableCases() []unavailableCase {
	return []unavailableCase{
		{"no home directory", func(p *projectWorld) workSource {
			path := filepath.Join(p.t.TempDir(), "config.json")
			require.NoError(p.t, writeConfigFile(path, `{"client":{"host":"host-a"}}`))
			env := configEnv(path)
			env.userHomeDir = func() (string, error) { return "", errors.New("no home here") }
			return newWorkSource(env, nil)
		}, "find home directory: no home here; set it with utena config set work"},
		{"bd not found", func(*projectWorld) workSource {
			return func() (*work.Client, error) { return nil, errors.New("find bd: executable file not found in $PATH") }
		}, "executable file not found"},
		{"bd exits", func(p *projectWorld) workSource {
			p.shim.ReplyFor("count", "", "the database is down", 1)
			return p.source
		}, "the database is down"},
		{"unparsable output", func(p *projectWorld) workSource {
			p.shim.ReplyFor("count", "garbage", "", 0)
			return p.source
		}, "not a count by status"},
		{"bd that never ends", func(p *projectWorld) workSource {
			p.work.Timeout = "300ms"
			p.shim.BlockUntilKilled()
			return p.source
		}, "deadline exceeded"},
		{"no source at all", func(*projectWorld) workSource { return nil }, "no source for the work client"},
	}
}

func TestProjectLs_WhenTheCountsCannotBeHadRowsPrintWithDashesAndExitIsFour(t *testing.T) {
	t.Parallel()
	for _, tc := range unavailableCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.add("host-a", "alpha", "api")
			p.add("host-a", "tools")
			p.reply(countReply, itemsReply, itemsReply)
			src := tc.setup(p)

			start := time.Now()
			code, stdout, stderr := p.run(src, "project", "ls")

			assert.Equal(t, 4, code, stderr)
			assert.Equal(t, "alpha\t-\t-\t-\tapi\ntools\t-\t-\t-\t\n", stdout)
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

	code, stdout, stderr := p.run(p.source, "project", "ls")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Empty(t, p.shim.Calls())
}

func TestProjectLs_NoClientHostExitsTwo(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "")

	code, stdout, stderr := p.run(p.source, "project", "ls")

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

	code, stdout, stderr := p.run(p.source, "project", "rm", "alpha")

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

	code, stdout, stderr := p.run(p.source, "project", "rm", "alpha")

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
			p := newProjectWorld(t, "host-a")
			p.add("host-a", "alpha")
			src := tc.setup(p)

			code, stdout, stderr := p.run(src, "project", "rm", "alpha")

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

	code, stdout, stderr := p.run(p.source, "project", "rm", "alpha")

	assert.Equal(t, 3, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "project alpha is not known")
	assert.Empty(t, p.shim.Calls())
	assert.Equal(t, []string{"alpha"}, p.names("host-b"))
}

func TestProjectRm_NoClientHostExitsTwo(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "")

	code, _, stderr := p.run(p.source, "project", "rm", "alpha")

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
		code, _, stderr := p.run(p.source, args...)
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

func TestBuildWorkClient_ASectionWithAMissingFieldIsStillRefusedByTheRunner(t *testing.T) {
	t.Parallel()

	_, err := buildWorkClient(bd.NewShim(t).Path(), config.Work{Dir: "/a"}, nil)

	require.ErrorIs(t, err, bd.ErrNotConfigured)
	assert.Contains(t, err.Error(), "utena config set work [DIR] [--shared-dir DIR] [--port PORT]")
}

func TestWorkSource_ANilSourceNeverFallsThroughToTheProductionLookup(t *testing.T) {
	t.Parallel()
	_, err := workSource(nil).client()
	assert.ErrorIs(t, err, errNoWorkSource)
}
