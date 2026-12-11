package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func goalJSON(id string, labels ...string) string {
	return item(id, "Goal", "epic", "open", "", "", labels...)
}

func item(id, title, typ, status, assignee, parent string, labels ...string) string {
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = fmt.Sprintf("%q", l)
	}
	s := fmt.Sprintf("{\"id\":%q,\"title\":%q,\"status\":%q,\"issue_type\":%q,\"labels\":[%s]", id, title, status, typ, strings.Join(quoted, ","))
	if assignee != "" {
		s += fmt.Sprintf(",\"assignee\":%q", assignee)
	}
	if parent != "" {
		s += fmt.Sprintf(",\"parent\":%q", parent)
	}
	return s + "}"
}

func timed(js, created, updated, closed string) string {
	for k, v := range map[string]string{"created_at": created, "updated_at": updated, "closed_at": closed} {
		if v != "" {
			js = strings.TrimSuffix(js, "}") + fmt.Sprintf(",%q:%q}", k, v)
		}
	}
	return js
}

func list(items ...string) string { return "[" + strings.Join(items, ",") + "]" }

func (p *projectWorld) pre(actor string) []string {
	return []string{"--actor", actor, "-C", p.work.Dir}
}

func (p *projectWorld) args() [][]string {
	var out [][]string
	for _, c := range p.shim.Calls() {
		out = append(out, c.Args)
	}
	return out
}

func (p *projectWorld) call(actor string, rest ...string) []string {
	return append(p.pre(actor), rest...)
}

func (p *projectWorld) writes() [][]string {
	var out [][]string
	for _, a := range p.args() {
		switch a[4] {
		case "create", "note", "label", "close", "update", "unclaim":
			out = append(out, a)
		default:
			if containsArg(a, "--claim") {
				out = append(out, a)
			}
		}
	}
	return out
}

func (p *projectWorld) withAgent(ws, name string) {
	p.t.Helper()
	_, err := p.client.AddWorkspace(context.Background(), ws, "host-a")
	require.NoError(p.t, err)
	p.addAgent(ws, name, "claude", "c1")
}

func TestWorkCaller_NeitherFlagNorVariableIsOwner(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.run("work", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{p.call("owner", "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly")}, p.args())
}

func TestWorkCaller_BothFlagsGiveWsDotName(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "ls", "--mine")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{p.call("ws.impl", "list", "--json", "--limit", "100", "--assignee", "ws.impl", "--readonly")}, p.args())
}

func TestWorkNew_AGoalIsAnEpicWithTheProjectLabel(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.shim.ReplyFor("create", "ut-p1\n", "", 0)

	code, stdout, stderr := p.run("work", "new", "-p", "alpha", "A goal")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-p1\n", stdout)
	assert.Equal(t, [][]string{p.call("owner", "create", "--title=A goal", "-t", "epic", "-l", "project:alpha,utena:approver:owner", "--silent")}, p.args())
}

func TestWorkNew_AGoalCanWaitForOtherWork(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.shim.ReplyFor("create", "ut-p2\n", "", 0)

	code, stdout, stderr := p.run("work", "new", "-p", "alpha", "A goal", "--after", "ut-p1", "--after", "ut-3")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-p2\n", stdout)
	assert.Equal(t, [][]string{p.call("owner", "create", "--title=A goal", "-t", "epic", "--deps", "ut-p1,ut-3", "-l", "project:alpha,utena:approver:owner", "--silent")}, p.args())
}

func TestWorkEdit_AGoalCanWaitButNotForItsOwnTasks(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	showTask(p, "epic")

	code, _, stderr := p.run("work", "edit", "ut-1.1", "--after", "ut-2")
	assert.Equal(t, 0, code, stderr)

	p = newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(item("ut-1", "G", "epic", "open", "", "", "project:alpha")), "", 0)
	code, _, stderr = p.run("work", "edit", "ut-1", "--after", "ut-1.2")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "ut-1.2")
}

func TestWorkNew_ATaskTakesTheParentsProject(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		flags  []string
		parent string
		want   []string
	}{
		"plain":             {nil, goalJSON("ut-p1", "project:alpha"), []string{"create", "--title=T", "-t", "task", "--parent", "ut-p1", "-l", "project:alpha,utena:approver:owner", "--silent"}},
		"-p equal":          {[]string{"-p", "alpha"}, goalJSON("ut-p1", "project:alpha"), []string{"create", "--title=T", "-t", "task", "--parent", "ut-p1", "-l", "project:alpha,utena:approver:owner", "--silent"}},
		"after and tags":    {[]string{"--after", "ut-p1.1", "--after", "ut-other.2", "--tag", "role:x", "--tag", "slow"}, goalJSON("ut-p1", "project:alpha"), []string{"create", "--title=T", "-t", "task", "--parent", "ut-p1", "--deps", "ut-p1.1,ut-other.2", "-l", "project:alpha,utena:approver:owner,role:x,slow", "--silent"}},
		"a split of a task": {nil, item("ut-p1", "Task", "task", "open", "", "ut-p0", "project:alpha", "role:y"), []string{"create", "--title=T", "-t", "task", "--parent", "ut-p1", "-l", "project:alpha,utena:approver:owner", "--silent"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("show", list(tc.parent), "", 0)
			p.shim.ReplyFor("create", "ut-p1.7\n", "", 0)

			code, stdout, stderr := p.run(append([]string{"work", "new", "T", "--parent", "ut-p1"}, tc.flags...)...)

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "ut-p1.7\n", stdout)
			assert.Equal(t, [][]string{p.call("owner", "show", "ut-p1", "--json", "--readonly"), p.call("owner", tc.want...)}, p.args())
		})
	}
}

func TestWorkNew_ATaskAsACallerRunsAsThatActor(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")
	p.shim.ReplyFor("show", list(goalJSON("ut-p1", "project:alpha")), "", 0)
	p.shim.ReplyFor("create", "ut-p1.1\n", "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "new", "T", "--parent", "ut-p1")

	assert.Equal(t, 0, code, stderr)
	for _, a := range p.args() {
		assert.Equal(t, []string{"--actor", "ws.impl"}, a[:2])
	}
}

func TestWorkNew_ATitleThatStartsWithADashReachesBdAttached(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(goalJSON("ut-p1", "project:alpha")), "", 0)
	p.shim.ReplyFor("create", "ut-p1.1\n", "", 0)

	code, _, stderr := p.run("work", "new", "--parent", "ut-p1", "--", "-dash title")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, p.call("owner", "create", "--title=-dash title", "-t", "task", "--parent", "ut-p1", "-l", "project:alpha,utena:approver:owner", "--silent"), p.args()[1])
}

func TestWorkNew_RulesThatCreateNothing(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		show  string
		flags []string
		code  int
		msg   string
	}{
		"another project than the parent's": {list(goalJSON("ut-p1", "project:alpha")), []string{"-p", "other"}, 1, "belongs to project alpha, not other"},
		"a parent with no label":            {list(goalJSON("ut-p1")), nil, 1, "ut-p1 has no project label"},
		"a parent with two labels":          {list(goalJSON("ut-p1", "project:a", "project:b")), nil, 1, "ut-p1 has more than one project label"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("show", tc.show, "", 0)

			code, stdout, stderr := p.run(append([]string{"work", "new", "T", "--parent", "ut-p1"}, tc.flags...)...)

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Empty(t, p.writes())
		})
	}

	t.Run("an unknown parent", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.shim.ReplyFor("show", "", "Issue ut-nope not found", 1)

		code, _, stderr := p.run("work", "new", "T", "--parent", "ut-nope")

		assert.Equal(t, 3, code, stderr)
		assert.Contains(t, stderr, "not found")
		assert.Empty(t, p.writes())
	})

	t.Run("an unknown project for a goal", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")

		code, _, stderr := p.run("work", "new", "-p", "alpha", "T")

		assert.Equal(t, 3, code, stderr)
		assert.Contains(t, stderr, "project alpha is not known")
		assert.Empty(t, p.args())
	})
}

func TestWorkNew_UsageErrorsMakeNoBdCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"a project tag":            {"work", "new", "T", "--parent", "ut-1", "--tag", "project:x"},
		"a bad tag":                {"work", "new", "T", "--parent", "ut-1", "--tag", "-x"},
		"a bad id":                 {"work", "new", "T", "--parent", "bad id"},
		"a bad after id":           {"work", "new", "T", "--parent", "ut-1", "--after", "a b"},
		"no title":                 {"work", "new", "--parent", "ut-1"},
		"an empty title":           {"work", "new", "", "--parent", "ut-1"},
		"a title with a newline":   {"work", "new", "a\nb", "-p", "alpha"},
		"tag without a parent":     {"work", "new", "T", "-p", "alpha", "--tag", "x"},
		"a goal without a project": {"work", "new", "T"},
		"a bad project name":       {"work", "new", "T", "-p", "Bad Name"},
		"two titles":               {"work", "new", "A", "B", "-p", "alpha"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.add("host-a", "alpha")

			code, stdout, stderr := p.runTable(args...)

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.Empty(t, p.args())
		})
	}
}

func TestWorkNew_OutputThatIsNotAnIdExitsFour(t *testing.T) {
	t.Parallel()
	for _, out := range []string{"", "two words\n", "ut-1\nut-2\n", "-x\n"} {
		p := newProjectWorld(t, "host-a")
		p.add("host-a", "alpha")
		p.shim.ReplyFor("create", out, "", 0)

		code, stdout, stderr := p.run("work", "new", "-p", "alpha", "T")

		assert.Equal(t, 4, code, "%q: %s", out, stderr)
		assert.Empty(t, stdout)
	}
}

func TestWorkLs_EachFormsExactBdArguments(t *testing.T) {
	t.Parallel()
	blockedReply := list(item("a", "T", "task", "open", "", ""), item("b", "E", "epic", "open", "", ""))
	tests := map[string]struct {
		args  []string
		reply string
		want  []string
	}{
		"default":          {[]string{"work", "ls"}, "[]", []string{"list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly"}},
		"project and tags": {[]string{"work", "ls", "-p", "alpha", "--tag", "role:x", "--tag", "slow"}, "[]", []string{"list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly"}},
		"ready":            {[]string{"work", "ls", "--state", "ready", "-p", "alpha"}, "[]", []string{"ready", "--json", "--limit", "100", "-t", "task", "-l", "project:alpha", "--readonly"}},
		"blocked":          {[]string{"work", "ls", "--state", "blocked", "--tag", "x"}, blockedReply, []string{"blocked", "--json", "-l", "x", "--readonly"}},
		"mine":             {[]string{"work", "ls", "--mine"}, "[]", []string{"list", "--json", "--limit", "100", "--assignee", "owner", "--readonly"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.Reply(tc.reply, "", 0)

			code, _, stderr := p.run(tc.args...)

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, [][]string{p.call("owner", tc.want...)}, p.args())
		})
	}

	t.Run("mine is the callers actor", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.withAgent("ws", "impl")
		p.shim.Reply("[]", "", 0)

		code, _, stderr := p.runAs("ws", "impl", "work", "ls", "--mine")

		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, [][]string{p.call("ws.impl", "list", "--json", "--limit", "100", "--assignee", "ws.impl", "--readonly")}, p.args())
	})
}

func TestWorkLs_ListLines(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.Reply(list(
		item("ut-1", "A goal", "epic", "open", "", "", "project:alpha"),
		item("ut-1.1", "A task", "task", "in_progress", "ws.impl", "ut-1", "project:alpha", "role:x"),
		item("ut-2", "A bug", "bug", "open", "", "", "project:a", "project:b"),
		item("ut-3", "No label", "task", "open", "", ""),
	), "", 0)

	code, stdout, stderr := p.run("work", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, "STATE   TITLE     HOLDER   WAITS ON  PROJECT  ID\nactive  A goal    -        -         alpha    ut-1\nactive    A task  ws.impl  -         alpha    ut-1.1\nready   A bug     -        -         a,b      ut-2\nready   No label  -        -         -        ut-3\n", stdout)
}

func rawTask(id, title, status, parent string, after ...string) string {
	deps := fmt.Sprintf("{\"id\":%q,\"dependency_type\":\"parent-child\"}", parent)
	for _, a := range after {
		deps += fmt.Sprintf(",{\"id\":%q,\"dependency_type\":\"blocks\"}", a)
	}
	return fmt.Sprintf("{\"id\":%q,\"title\":%q,\"status\":%q,\"issue_type\":\"task\",\"parent\":%q,\"labels\":[\"project:alpha\"],\"dependencies\":[%s]}", id, title, status, parent, deps)
}

func TestWorkLs_TheTreeNamesWhatATaskWaitsOnWithNoShowCall(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(
		item("ut-1", "Goal", "epic", "open", "", "", "project:alpha"),
		rawTask("ut-1.1", "Build", "open", "ut-1", "ut-7", "ut-8"),
		item("ut-7", "Elsewhere", "task", "open", "", "ut-6", "project:beta"),
	), "", 0)

	code, stdout, stderr := p.run("work", "ls", "-p", "alpha")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "STATE    TITLE    HOLDER  WAITS ON          PROJECT  ID\nwaiting  Goal     -       -                 alpha    ut-1\nwaiting    Build  -       Elsewhere (ut-7)  alpha    ut-1.1\n", stdout)
	assert.Equal(t, [][]string{p.call("owner", "list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly")}, p.args())
}

func TestWorkLs_JSONCarriesTheOpenItemsTheListedOnesWaitOn(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(rawTask("ut-1.1", "Build", "open", "ut-1", "ut-7"), item("ut-7", "Elsewhere", "task", "open", "", "ut-6", "project:beta")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json", "-p", "alpha")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"items":[{"id":"ut-1.1","title":"Build","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":["ut-7"]}],"waiting_on":[{"id":"ut-7","title":"Elsewhere","type":"task","status":"open","projects":["beta"],"tags":[],"parent":"ut-6","after":[]}]}`+"\n", stdout)
}

func TestWorkLs_AllAsksBdForClosedItemsToo(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(item("ut-1", "Goal", "epic", "open", "", "", "project:alpha"), item("ut-1.1", "Plan", "task", "closed", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--state", "all")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "STATE  TITLE   HOLDER  WAITS ON  PROJECT  ID\nempty  Goal    -       -         alpha    ut-1\ndone     Plan  -       -         alpha    ut-1.1\n", stdout)
	assert.Equal(t, [][]string{p.call("owner", "list", "--json", "--limit", "100", "--all", "--readonly")}, p.args())
}

func TestWorkLs_ReadyKeepsTheFlatTable(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("ready", list(item("ut-1.1", "Build", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--state", "ready")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ID      TYPE  STATUS  HOLDER  PROJECT  TITLE\nut-1.1  task  open    -       alpha    Build\n", stdout)
}

func TestWorkLs_ReadyMakesNoShowCallForWhatTasksWaitOn(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("ready", list(rawTask("ut-1.1", "Build", "open", "ut-1", "ut-7")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--state", "ready", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, `"waiting_on":[]`)
	assert.Equal(t, [][]string{p.call("owner", "ready", "--json", "--limit", "100", "-t", "task", "--readonly")}, p.args())
}

func TestWorkLs_MineAsAnAgentSaysNothingOfTheScope(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "ls", "--assignee", "me")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
}

func TestWorkLs_BlockedListsTasksAndWaitingGoals(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.Reply(list(item("a", "T", "task", "open", "", "", "project:x"), item("b", "E", "epic", "open", "", "", "project:x")), "", 0)

	_, stdout, _ := p.run("work", "ls", "--state", "blocked")

	assert.Equal(t, "ID  TYPE  STATUS  HOLDER  PROJECT  TITLE\na   task  open    -       x        T\nb   goal  open    -       x        E\n", stdout)
}

func TestWorkLs_AHundredResultsPrintTheNote(t *testing.T) {
	t.Parallel()
	for _, n := range []int{99, 100} {
		p := newProjectWorld(t, "host-a")
		var items []string
		for i := 0; i < n; i++ {
			items = append(items, item(fmt.Sprintf("ut-%d", i), "T", "task", "open", "", "", "project:x"))
		}
		p.shim.Reply(list(items...), "", 0)

		code, stdout, stderr := p.run("work", "ls")

		assert.Equal(t, 0, code)
		assert.Equal(t, n+1, strings.Count(stdout, "\n"))
		if n == 100 {
			assert.Equal(t, "utena: work ls: showing the first 100 items\n", stderr)
		} else {
			assert.Empty(t, stderr)
		}
	}
	p := newProjectWorld(t, "host-a")
	var items []string
	for i := 0; i < 130; i++ {
		items = append(items, item(fmt.Sprintf("ut-%d", i), "T", "task", "open", "", "", "project:x"))
	}
	p.shim.Reply(list(items...), "", 0)
	code, stdout, stderr := p.run("work", "ls", "--state", "blocked")
	assert.Equal(t, 0, code)
	assert.Equal(t, 101, strings.Count(stdout, "\n"), "blocked has no bd limit, so it is cut here")
	assert.Contains(t, stderr, "showing the first 100 items")
}

func TestWorkShow_OneItemWithItsNotesAndTasks(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	show := "[{\"id\":\"ut-1.2\",\"title\":\"The task\",\"status\":\"in_progress\",\"issue_type\":\"task\",\"assignee\":\"ws.impl\",\"labels\":[\"project:alpha\",\"role:x\",\"slow\"],\"parent\":\"ut-1\",\"notes\":\"pr=7\\nhead=abc\"," +
		"\"dependencies\":[{\"id\":\"ut-1.1\",\"dependency_type\":\"blocks\",\"labels\":[\"project:alpha\"]},{\"id\":\"ut-1\",\"dependency_type\":\"parent-child\"},{\"id\":\"ut-9\",\"depends_on_id\":\"ut-9\",\"type\":\"blocks\"}]}]"
	p.shim.ReplyFor("show", show, "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-1.1", "ut-9"}, list(item("ut-1.1", "First", "task", "open", "", "ut-1", "project:alpha"), item("ut-9", "Nine", "task", "closed", "", "")), "", 0)
	p.shim.ReplyFor("children", list(item("ut-1.2.1", "Sub one", "task", "closed", "", "ut-1.2"), item("ut-1.2.2", "Sub two", "task", "open", "ws.other", "ut-1.2")), "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-1", "--json", "--readonly"}, list(goalJSON("ut-1", "project:alpha")), "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-1.1", "--json", "--readonly"}, list(item("ut-1.1", "First", "task", "open", "", "ut-1", "project:alpha")), "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-9", "--json", "--readonly"}, list(item("ut-9", "Nine", "task", "closed", "", "")), "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-1.2\tThe task\n"+
		"type: task\n"+
		"project: alpha\n"+
		"status: in_progress\n"+
		"state: active\n"+
		"holder: ws.impl\n"+
		"tags: role:x,slow\n"+
		"parent: ut-1\n"+
		"after: ut-1.1 (First), ut-9\n"+
		"notes:\n"+
		"  1. pr=7\n"+
		"  2. head=abc\n"+
		"tasks:\n"+
		"ID        STATUS  HOLDER    TITLE\nut-1.2.1  closed  -         Sub one\nut-1.2.2  open    ws.other  Sub two\n"+
		"linked:\n"+
		"  goal ut-1 (open): Goal\n"+
		"  after ut-1.1 (open): First\n"+
		"  after ut-9 (closed): Nine\n", stdout)
	calls := p.args()
	require.Len(t, calls, 6)
	assert.ElementsMatch(t, [][]string{p.call("owner", "show", "ut-1.2", "--json", "--readonly"), p.call("owner", "children", "ut-1.2", "--json", "--readonly")}, calls[:2])
	assert.Equal(t, p.call("owner", "show", "ut-1.1", "ut-9", "--json", "--readonly"), calls[2])
	assert.Equal(t, [][]string{p.call("owner", "show", "ut-1", "--json", "--readonly"), p.call("owner", "show", "ut-1.1", "--json", "--readonly"), p.call("owner", "show", "ut-9", "--json", "--readonly")}, calls[3:])
}

func TestWorkShow_AGoalWithNothingElse(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:a", "project:b")), "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	_, stdout, _ := p.run("work", "show", "ut-1")

	assert.Equal(t, "ut-1\tGoal\ntype: goal\nproject: a,b\nstatus: open\nstate: empty\nholder: -\ntags: -\n", stdout)
}

func TestWorkShow_ACloseReasonFollowsTheStatus(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		reason string
		want   string
	}{
		"one line":     {`"close_reason":"merged in 7",`, "status: closed\nstate: done\nclose reason: merged in 7\nholder: -\n"},
		"several":      {`"close_reason":"merged in 7\nfollow-up: ut-9",`, "status: closed\nstate: done\nclose reason:\n  merged in 7\n  follow-up: ut-9\nholder: -\n"},
		"none":         {"", "status: closed\nstate: done\nholder: -\n"},
		"an empty one": {`"close_reason":"",`, "status: closed\nstate: done\nholder: -\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("show", "[{"+tc.reason+`"id":"ut-1.2","title":"T","status":"closed","issue_type":"task","labels":["project:alpha"]}]`, "", 0)
			p.shim.ReplyFor("children", "[]", "", 0)

			code, stdout, stderr := p.run("work", "show", "ut-1.2")

			assert.Equal(t, 0, code, stderr)
			assert.Contains(t, stdout, tc.want)
		})
	}
}

func TestWorkShow_JSONIsTheShowResponse(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", `[{"id":"ut-1.2","title":"The task","status":"closed","issue_type":"task","labels":["project:alpha"],"parent":"ut-1","notes":"n","close_reason":"merged in 7"}]`, "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-1", "--json", "--readonly"}, list(goalJSON("ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"item":{"id":"ut-1.2","title":"The task","type":"task","status":"closed","projects":["alpha"],"tags":[],"parent":"ut-1","after":[],"notes":"n","close_reason":"merged in 7"},"tasks":[],"waiting_on":[],"linked":[{"relation":"goal","item":{"id":"ut-1","title":"Goal","type":"goal","status":"open","projects":["alpha"],"tags":[],"after":[]},"artifacts":[]}],"artifacts":[]}`+"\n", stdout)
}

func TestWorkShow_UsageErrors(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"no id":   {"work", "show"},
		"two ids": {"work", "show", "a", "b"},
		"bad id":  {"work", "show", "bad id"},
		"a flag":  {"work", "show", "ut-1", "--ready"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, _ := p.runTable(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Empty(t, p.args())
		})
	}
}

func TestWorkLs_JSONIsTheListResponse(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.Reply(list(item("ut-1", "A goal", "epic", "open", "", "", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"items":[{"id":"ut-1","title":"A goal","type":"goal","status":"open","projects":["alpha"],"tags":[],"after":[]}],"waiting_on":[]}`+"\n", stdout)
}

func TestWorkLs_JSONOfNothingIsAnEmptyList(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.Reply("[]", "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"items":[],"waiting_on":[]}`+"\n", stdout)
}

func TestWorkLs_JSONWithNoGoalsSaysSoOnBothStreams(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"items":[],"no_goals":true,"waiting_on":[]}`+"\n", stdout)
	assert.Equal(t, "utena: work ls: showing only the goals given to workspace ws\nutena: work ls: no goals are given to workspace ws\n", stderr)
	p.noCalls()
}

func TestWorkLs_JSONOfAHundredItemsStillSaysSoOnStderr(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	var items []string
	for i := 0; i < 100; i++ {
		items = append(items, item(fmt.Sprintf("ut-%d", i), "T", "task", "open", "", "", "project:x"))
	}
	p.shim.Reply(list(items...), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json")

	assert.Equal(t, 0, code)
	assert.Equal(t, 1, strings.Count(stdout, "\n"))
	var got api.WorkListResponse
	require.NoError(t, json.Unmarshal([]byte(stdout), &got))
	assert.Len(t, got.Items, 100)
	assert.Equal(t, "utena: work ls: showing the first 100 items\n", stderr)
}

func TestWorkLs_UsageErrors(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"ready and blocked": {"work", "ls", "--ready", "--blocked"},
		"blocked and mine":  {"work", "ls", "--state", "blocked", "--mine"},
		"an id":             {"work", "ls", "ut-1"},
		"an id and -p":      {"work", "ls", "ut-1", "-p", "alpha"},
		"an id and --ready": {"work", "ls", "ut-1", "--state", "ready"},
		"a bad tag":         {"work", "ls", "--tag", "project:x"},
		"two ids":           {"work", "ls", "a", "b"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, _ := p.runTable(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Empty(t, p.args())
		})
	}
}

func TestWorkNoteTagClose_ExactArguments(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args []string
		want []string
	}{
		"note":                 {[]string{"work", "note", "ut-1", "pr=7 head=abc"}, []string{"note", "ut-1", "--", "pr=7 head=abc"}},
		"a note with a dash":   {[]string{"work", "note", "ut-1", "--", "-x leading"}, []string{"note", "ut-1", "--", "-x leading"}},
		"tag":                  {[]string{"work", "tag", "ut-1", "stuck"}, []string{"label", "add", "ut-1", "stuck"}},
		"several tags":         {[]string{"work", "tag", "ut-1", "stuck", "role:x", "ready-to-merge"}, []string{"label", "add", "ut-1", "stuck,role:x,ready-to-merge"}},
		"close":                {[]string{"work", "close", "ut-1"}, []string{"close", "ut-1"}},
		"close with a reason":  {[]string{"work", "close", "ut-1", "--reason", "merged in 7"}, []string{"close", "ut-1", "--reason=merged in 7"}},
		"a reason with a dash": {[]string{"work", "close", "ut-1", "--reason=-x done"}, []string{"close", "ut-1", "--reason=-x done"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, 0, code, stderr)
			assert.Empty(t, stdout)
			assert.Equal(t, [][]string{p.call("owner", tc.want...)}, p.args())
		})
	}

	t.Run("as a caller", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.withAgent("ws", "impl")

		code, _, stderr := p.runAs("ws", "impl", "work", "note", "ut-1", "hi")

		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, [][]string{p.call("ws.impl", "note", "ut-1", "--", "hi")}, p.args())
	})
}

func TestWorkNote_EditAndRemoveByNumber(t *testing.T) {
	t.Parallel()
	withNotes := strings.TrimSuffix(item("ut-1", "T", "task", "open", "", ""), "}") + `,"notes":"first\nsecond\nthird"}`
	tests := map[string]struct {
		args []string
		want []string
	}{
		"edit the second":  {[]string{"work", "note", "ut-1", "--edit", "2", "fixed"}, []string{"update", "ut-1", "--notes=first\nfixed\nthird"}},
		"remove the first": {[]string{"work", "note", "ut-1", "--rm", "1"}, []string{"update", "ut-1", "--notes=second\nthird"}},
		"remove the last":  {[]string{"work", "note", "ut-1", "--rm", "3"}, []string{"update", "ut-1", "--notes=first\nsecond"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("show", list(withNotes), "", 0)

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, 0, code, stderr)
			assert.Empty(t, stdout)
			assert.Equal(t, [][]string{p.call("owner", tc.want...)}, p.writes())
		})
	}

	t.Run("the only note leaves none", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.shim.ReplyFor("show", list(strings.TrimSuffix(item("ut-1", "T", "task", "open", "", ""), "}")+`,"notes":"only"}`), "", 0)

		code, _, stderr := p.run("work", "note", "ut-1", "--rm", "1")

		assert.Equal(t, 0, code, stderr)
		assert.Equal(t, [][]string{p.call("owner", "update", "ut-1", "--notes=")}, p.writes())
	})

	t.Run("a number with no note writes nothing", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.shim.ReplyFor("show", list(withNotes), "", 0)

		code, _, stderr := p.run("work", "note", "ut-1", "--rm", "4")

		assert.Equal(t, 2, code)
		assert.Contains(t, stderr, "has 3 notes")
		assert.Empty(t, p.writes())
	})

	for name, args := range map[string][]string{
		"number zero":        {"work", "note", "ut-1", "--rm", "0"},
		"edit without text":  {"work", "note", "ut-1", "--edit", "1"},
		"edit and remove":    {"work", "note", "ut-1", "--edit", "1", "--rm", "2", "x"},
		"remove with a text": {"work", "note", "ut-1", "--rm", "1", "x"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, _, _ := p.run(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, p.args())
		})
	}
}

func TestWorkNoteTagClose_BdAnswers(t *testing.T) {
	t.Parallel()
	refusal := "cannot close ut-1: 3 open child issue(s); close children first or use --force to override"
	tests := map[string]struct {
		args   []string
		stderr string
		status int
		code   int
		msg    string
	}{
		"close refused":        {[]string{"work", "close", "ut-1"}, refusal, 1, 1, refusal},
		"close of a held task": {[]string{"work", "close", "ut-1"}, "cannot close ut-1: assignee is \"owner\", actor is \"ws.x\"; reclaim or use --force to override", 1, 1, "assignee is"},
		"close, no issue":      {[]string{"work", "close", "ut-nope"}, "Error: resolving \"ut-nope\": no issue found matching \"ut-nope\"", 1, 3, "no issue found"},
		"note, no issue":       {[]string{"work", "note", "ut-nope", "x"}, "Error: resolving \"ut-nope\": no issue found matching \"ut-nope\"", 1, 3, "no issue found"},
		"tag, no issue":        {[]string{"work", "tag", "ut-nope", "x"}, "Error: resolving \"ut-nope\": no issue found matching \"ut-nope\"", 1, 3, "no issue found"},
		"another bd failure":   {[]string{"work", "note", "ut-1", "x"}, "dolt exploded", 1, 1, "dolt exploded"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.Reply("", tc.stderr, tc.status)

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.True(t, strings.HasPrefix(stderr, "utena: work "), stderr)
			assert.Contains(t, stderr, tc.msg)
		})
	}
}

func TestWorkNoteTagClose_UsageErrorsMakeNoBdCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"a note of -f":                       {"work", "note", "ut-1", "--", "-f"},
		"a note of --force":                  {"work", "note", "ut-1", "--", "--force"},
		"an empty note":                      {"work", "note", "ut-1", ""},
		"a note with a newline":              {"work", "note", "ut-1", "a\nb"},
		"a bad id":                           {"work", "note", "bad id", "x"},
		"note with one operand":              {"work", "note", "ut-1"},
		"a project tag":                      {"work", "tag", "ut-1", "project:x"},
		"a bad tag":                          {"work", "tag", "ut-1", "a b"},
		"one good, one bad tag":              {"work", "tag", "ut-1", "ok", "-x"},
		"tag without a tag":                  {"work", "tag", "ut-1"},
		"a bad close id":                     {"work", "close", "-x"},
		"an empty reason":                    {"work", "close", "ut-1", "--reason", ""},
		"a reason with a newline":            {"work", "close", "ut-1", "--reason", "a\nb"},
		"an answer with a control character": {"work", "close", "ut-1", "--answer", "changes", "--reason", "a\x1bb"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, _ := p.runTable(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Empty(t, p.args())
		})
	}
}

type moveTree struct {
	p *projectWorld
}

func (m moveTree) setup(rootLabels, c1Labels, g1Labels []string) {
	p := m.p
	p.shim.ReplyWhen([]string{"show", "ut-1"}, list(item("ut-1", "Goal", "epic", "open", "", "", rootLabels...)), "", 0)
	p.shim.ReplyWhen([]string{"children", "ut-1"}, list(
		item("ut-1.1", "One", "task", "open", "", "ut-1", c1Labels...),
		item("ut-1.2", "Two", "task", "open", "", "ut-1", "project:new")), "", 0)
	p.shim.ReplyWhen([]string{"children", "ut-1.1"}, list(item("ut-1.1.1", "Done", "task", "closed", "", "ut-1.1", g1Labels...)), "", 0)
	p.shim.Reply("[]", "", 0)
}

func TestWorkMove_WalksTheTreeAndRelabelsRootFirst(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "new")
	moveTree{p}.setup([]string{"project:old"}, []string{"project:old", "project:older"}, []string{"project:old"})

	code, stdout, stderr := p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-1", "--json", "--readonly"),
		p.call("owner", "children", "ut-1", "--json", "--readonly"),
		p.call("owner", "children", "ut-1.1", "--json", "--readonly"),
		p.call("owner", "children", "ut-1.1.1", "--json", "--readonly"),
		p.call("owner", "children", "ut-1.2", "--json", "--readonly"),
		p.call("owner", "label", "add", "ut-1", "project:new"),
		p.call("owner", "label", "remove", "ut-1", "project:old"),
		p.call("owner", "label", "add", "ut-1.1", "project:new"),
		p.call("owner", "label", "remove", "ut-1.1", "project:old,project:older"),
		p.call("owner", "label", "add", "ut-1.1.1", "project:new"),
		p.call("owner", "label", "remove", "ut-1.1.1", "project:old"),
	}, p.args())
	for _, a := range p.args() {
		assert.NotContains(t, a, "--force")
	}
}

func TestWorkMove_ARefusalStopsWithTheCountAndASecondRunFinishes(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "new")
	tree := moveTree{p}
	tree.setup([]string{"project:old"}, []string{"project:old"}, []string{"project:old"})
	p.shim.ReplyWhen([]string{"label", "add", "ut-1.1"}, "", "label refused", 1)

	code, stdout, stderr := p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 1, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: work move: stopped at ut-1.1: label refused; 1 of 4 items moved; run the same command again to finish\n", stderr)
	assert.Len(t, p.writes(), 3)

	before := len(p.args())
	tree.setup([]string{"project:new"}, []string{"project:old"}, []string{"project:old"})
	p.shim.ReplyWhen([]string{"label", "add", "ut-1.1"}, "", "", 0)
	code, _, stderr = p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 0, code, stderr)
	var again [][]string
	for _, a := range p.args()[before:] {
		if a[4] == "label" {
			again = append(again, a)
		}
	}
	assert.Equal(t, [][]string{
		p.call("owner", "label", "add", "ut-1.1", "project:new"),
		p.call("owner", "label", "remove", "ut-1.1", "project:old"),
		p.call("owner", "label", "add", "ut-1.1.1", "project:new"),
		p.call("owner", "label", "remove", "ut-1.1.1", "project:old"),
	}, again)
}

func TestWorkMove_ATaskWithAParentIsRefusedWithNoLabelCall(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "new")
	p.shim.ReplyFor("show", list(item("ut-1.1", "T", "task", "open", "", "ut-1", "project:old")), "", 0)

	code, _, stderr := p.run("work", "move", "ut-1.1", "-p", "new")

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "ut-1.1 is a task of ut-1; move the goal")
	assert.Empty(t, p.writes())
	assert.Len(t, p.args(), 1)
}

func TestWorkMove_MoreThanFiveHundredItemsExitOneBeforeAnyChange(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "new")
	p.shim.ReplyWhen([]string{"show", "ut-1"}, list(goalJSON("ut-1", "project:old")), "", 0)
	var kids []string
	for i := 0; i < 500; i++ {
		kids = append(kids, item(fmt.Sprintf("ut-1.%d", i), "T", "task", "open", "", "ut-1", "project:old"))
	}
	p.shim.ReplyWhen([]string{"children", "ut-1"}, list(kids...), "", 0)
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "more than 500 items")
	assert.Empty(t, p.writes())
}

func TestWorkMove_UnknownProjectUnknownItemAndUsage(t *testing.T) {
	t.Parallel()
	t.Run("an unknown project", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")

		code, _, stderr := p.run("work", "move", "ut-1", "-p", "ghost")

		assert.Equal(t, 3, code, stderr)
		assert.Contains(t, stderr, "project ghost is not known")
		assert.Empty(t, p.args())
	})
	t.Run("an unknown item", func(t *testing.T) {
		t.Parallel()
		p := newProjectWorld(t, "host-a")
		p.add("host-a", "new")
		p.shim.ReplyFor("show", "", "Issue ut-nope not found", 1)

		code, _, stderr := p.run("work", "move", "ut-nope", "-p", "new")

		assert.Equal(t, 3, code, stderr)
		assert.Empty(t, p.writes())
	})
	for name, args := range map[string][]string{
		"no project": {"work", "move", "ut-1"},
		"a bad id":   {"work", "move", "bad id", "-p", "new"},
		"a bad name": {"work", "move", "ut-1", "-p", "Bad Name"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			code, _, _ := p.runTable(args...)
			assert.Equal(t, 2, code)
			assert.Empty(t, p.args())
		})
	}
}

func TestWork_EveryCommandExitsFourWhenBdCannotBeRun(t *testing.T) {
	t.Parallel()
	commands := map[string][]string{
		"new a goal": {"work", "new", "-p", "alpha", "T"},
		"new a task": {"work", "new", "T", "--parent", "ut-1"},
		"ls":         {"work", "ls"},
		"show":       {"work", "show", "ut-1"},
		"note":       {"work", "note", "ut-1", "x"},
		"tag":        {"work", "tag", "ut-1", "x"},
		"close":      {"work", "close", "ut-1"},
		"move":       {"work", "move", "ut-1", "-p", "alpha"},
	}
	for _, tc := range unavailableCases() {
		if tc.projectOnly {
			continue
		}
		for name, args := range commands {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				t.Parallel()
				p := tc.world(t)
				p.add("host-a", "alpha")
				tc.setup(p)

				code, stdout, stderr := p.runTable(args...)

				assert.Equal(t, 4, code, stderr)
				assert.Empty(t, stdout)
				assert.True(t, strings.HasPrefix(stderr, "utena: work ") || strings.HasPrefix(stderr, "utena: work: find home directory"), stderr)
				assert.Equal(t, []string{"alpha"}, p.names("host-a"), "the utena server is untouched")
			})
		}
	}
}

func TestWork_ReadsAreReadOnlyAndWritesAreNot(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.add("host-a", "new")
	p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:alpha")), "", 0)
	p.shim.ReplyFor("create", "ut-1.1\n", "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyFor("list", "[]", "", 0)
	p.shim.ReplyFor("ready", "[]", "", 0)
	p.shim.ReplyFor("blocked", "[]", "", 0)

	for _, args := range [][]string{
		{"work", "new", "-p", "alpha", "P"},
		{"work", "new", "T", "--parent", "ut-1"},
		{"work", "ls"},
		{"work", "ls", "--state", "ready"},
		{"work", "ls", "--state", "blocked"},
		{"work", "show", "ut-1"},
		{"work", "note", "ut-1", "x"},
		{"work", "tag", "ut-1", "x"},
		{"work", "close", "ut-1"},
		{"work", "move", "ut-1", "-p", "new"},
	} {
		code, _, stderr := p.runTable(args...)
		require.Equal(t, 0, code, "%v: %s", args, stderr)
	}

	writeVerbs := map[string]bool{"create": true, "note": true, "label": true, "close": true}
	for _, a := range p.args() {
		last := a[len(a)-1]
		if writeVerbs[a[4]] {
			assert.NotContains(t, a, "--readonly", a)
		} else {
			assert.Equal(t, "--readonly", last, a)
		}
		assert.NotContains(t, a, "--force")
		assert.Equal(t, "owner", a[1])
	}
}

func TestWorkMove_AWalkThatCannotBeReadExitsFourBeforeAnyChange(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "new")
	p.shim.ReplyWhen([]string{"show", "ut-1"}, list(goalJSON("ut-1", "project:old")), "", 0)
	p.shim.ReplyWhen([]string{"children", "ut-1"}, "garbage", "", 0)

	code, _, stderr := p.run("work", "move", "ut-1", "-p", "new")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, p.writes())
}

func TestWorkTag_RmRemovesEachTagWithItsOwnCall(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, stdout, stderr := p.run("work", "tag", "ut-1", "stuck", "slow", "--rm")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{p.call("owner", "label", "remove", "ut-1", "stuck"), p.call("owner", "label", "remove", "ut-1", "slow")}, p.args())
}

func TestWorkLs_MineReadyListsWhatTakeWouldClaimForAnAgentCaller(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:x")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(item("ut-1.1", "A", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls", "--mine", "--state", "ready", "--tag", "role:y")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ID      TYPE  STATUS  HOLDER  PROJECT  TITLE\nut-1.1  task  open    -       alpha    A\n", stdout)
	assert.Equal(t, [][]string{p.call("ws.impl", "ready", "--parent", "ut-1", "-t", "task", "--json", "--limit", "100", "-l", "role:y", "-l", "role:x", "--readonly")}, p.args())
}

func TestWorkLs_MineReadyRefusesTheOwnerAndAnAgentWithNoTags(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"the owner":             {"work", "ls", "--mine", "--state", "ready"},
		"an agent with no tags": {"work", "ls", "--mine", "--state", "ready", "-w", "ws", "--as", "impl"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := scopeWorld(t)

			code, stdout, _ := p.runTable(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Empty(t, p.args())
		})
	}
}

func TestWorkLs_MineReadyJSONIsTheListResponse(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:x")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(item("ut-1.1", "A", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls", "--mine", "--state", "ready", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"items":[{"id":"ut-1.1","title":"A","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[]}],"waiting_on":[]}`+"\n", stdout)
}

func TestWorkLs_MineReadyIsTheFlatTableAndStatesTheScope(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:x")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(item("ut-1.1", "A", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "ls", "--mine", "--state", "ready")

	assert.Equal(t, 0, code)
	assert.Equal(t, "utena: work ls: showing only the goals given to workspace ws\n", stderr)
	assert.Equal(t, "ID      TYPE  STATUS  HOLDER  PROJECT  TITLE\nut-1.1  task  open    -       alpha    A\n", stdout)
}

func TestWorkLs_JSONCarriesTheCreatorWhenBdReportsOne(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(openList, list(createdBy(task("ut-1.1", "open"), "ws.impl"), task("ut-1.2", "open")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"items":[{"id":"ut-1.1","title":"Tut-1.1","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[],"creator":"ws.impl","approver":"ws.impl","approver_default":true},{"id":"ut-1.2","title":"Tut-1.2","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[]}],"waiting_on":[]}`+"\n", stdout)
}

func TestWorkLs_JSONCarriesTheTimesWhenBdGivesThem(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(openList, list(timed(task("ut-1.1", "open"), "2026-12-05T01:00:00Z", "2026-12-05T02:00:00.123456Z", ""), task("ut-1.2", "open")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"items":[{"id":"ut-1.1","title":"Tut-1.1","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[],"created_at":"2026-12-05T01:00:00Z","updated_at":"2026-12-05T02:00:00.123456Z"},{"id":"ut-1.2","title":"Tut-1.2","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[]}],"waiting_on":[]}`+"\n", stdout)
}

func TestWorkLs_AWaitingOnGateCarriesItsCreatedAt(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(rawTask("ut-1.1", "Build", "open", "ut-1", "ut-7"), timed(item("ut-7", "Elsewhere", "gate", "open", "", "ut-6", "project:beta"), "2026-12-05T01:00:00Z", "2026-12-05T01:00:00Z", "")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json", "-p", "alpha")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, `"waiting_on":[{"id":"ut-7"`)
	assert.Contains(t, stdout, `"created_at":"2026-12-05T01:00:00Z"`)
}

func TestWorkShow_JSONCarriesTheTimesAndAClosedAtOnlyWhenClosed(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", "["+timed(item("ut-1.2", "The task", "task", "closed", "", "ut-1", "project:alpha"), "2026-12-04T09:00:00Z", "2026-12-04T10:00:00Z", "2026-12-04T10:00:00Z")+"]", "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-1", "--json", "--readonly"}, list(goalJSON("ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, `{"item":{"id":"ut-1.2","title":"The task","type":"task","status":"closed","projects":["alpha"],"tags":[],"parent":"ut-1","after":[],"created_at":"2026-12-04T09:00:00Z","updated_at":"2026-12-04T10:00:00Z","closed_at":"2026-12-04T10:00:00Z"},"tasks":[],"waiting_on":[],"linked":[{"relation":"goal","item":{"id":"ut-1","title":"Goal","type":"goal","status":"open","projects":["alpha"],"tags":[],"after":[]},"artifacts":[]}],"artifacts":[]}`+"\n", stdout)
}

func TestWorkShow_TextPrintsTheAgesAgainstTheClock(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		created, updated, closed string
		want                     string
	}{
		"just now":     {"2026-12-05T11:59:30Z", "2026-12-05T11:59:30Z", "", "status: open\nstate: ready\ncreated: just now\nupdated: just now\nholder: -\n"},
		"minutes":      {"2026-12-05T11:15:00Z", "2026-12-05T11:59:00Z", "", "created: 45 m ago\nupdated: 1 m ago\n"},
		"hours":        {"2026-12-05T09:30:00Z", "2026-12-05T10:00:00Z", "", "created: 2 h ago\nupdated: 2 h ago\n"},
		"days":         {"2026-12-02T11:00:00Z", "2026-12-04T12:00:00Z", "", "created: 3 d ago\nupdated: 1 d ago\n"},
		"a future one": {"2026-12-05T12:30:00Z", "2026-12-05T12:30:00Z", "", "created: just now\nupdated: just now\n"},
		"closed":       {"2026-12-02T12:00:00Z", "2026-12-05T10:00:00Z", "2026-12-05T10:00:00Z", "created: 3 d ago\nupdated: 2 h ago\nclosed: 2 h ago\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.env.now = func() time.Time { return now }
			status := "open"
			if tc.closed != "" {
				status = "closed"
			}
			p.shim.ReplyFor("show", "["+timed(item("ut-1.2", "T", "task", status, "", "ut-1", "project:alpha"), tc.created, tc.updated, tc.closed)+"]", "", 0)
			p.shim.ReplyFor("children", "[]", "", 0)

			code, stdout, stderr := p.run("work", "show", "ut-1.2")

			assert.Equal(t, 0, code, stderr)
			assert.Contains(t, stdout, tc.want)
			if tc.closed == "" {
				assert.NotContains(t, stdout, "closed:")
			}
		})
	}
}
