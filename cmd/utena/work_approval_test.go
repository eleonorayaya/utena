package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func markedTask(id, assignee string, labels ...string) string {
	return createdBy(item(id, "T"+id, "task", "in_progress", assignee, "ut-1", append([]string{"project:alpha"}, labels...)...), "owner")
}

func TestWorkNew_TheApproverIsALabelAtCreate(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args  []string
		label string
	}{
		"the default": {nil, "project:alpha,utena:approver:owner"},
		"none":        {[]string{"--approver", "none"}, "project:alpha,utena:approver:none"},
		"me":          {[]string{"--approver", "me"}, "project:alpha,utena:approver:owner"},
		"a person":    {[]string{"--approver", "person:ann"}, "project:alpha,utena:approver:person:ann"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.add("host-a", "alpha")
			p.shim.ReplyFor("create", "ut-9\n", "", 0)

			code, stdout, stderr := p.run(append([]string{"work", "new", "A goal", "-p", "alpha"}, tc.args...)...)

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "ut-9\n", stdout)
			assert.Equal(t, [][]string{p.call("owner", "create", "--title=A goal", "-t", "epic", "-l", tc.label, "--silent", "--id=ut-1")}, p.args())
		})
	}
}

func TestWorkNew_ABadApproverIsAUsageErrorAndAnUnknownAgentIsNotFound(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()

	code, stdout, stderr := p.run("work", "new", "G", "-p", "alpha", "--approver", "bob")
	assert.Equal(t, 2, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "--approver")

	code, _, stderr = p.run("work", "new", "G", "-p", "alpha", "--approver", "ws.ghost")
	assert.Equal(t, 3, code, stderr)
	assert.Contains(t, stderr, "agent ghost is not in workspace ws")
	assert.Empty(t, p.args())
}

func TestWorkDone_ClosesAnItemWithNoApproverAndMarksTheRest(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyFor("show", list(markedTask("ut-1.1", "owner", "utena:approver:none")), "", 0)

	code, stdout, stderr := p.run("work", "done", "ut-1.1", "--reason", "shipped")
	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{p.call("owner", "close", "ut-1.1", "--reason=done by owner: shipped")}, p.writes())

	p = newProjectWorld(t, "host-a")
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyFor("show", list(markedTask("ut-1.1", "owner", "utena:approver:person:ann")), "", 0)

	code, _, stderr = p.run("work", "done", "ut-1.1")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{p.call("owner", "label", "add", "ut-1.1", "utena:done")}, p.writes())
}

func TestWorkDone_TheStateRulesExitOneAndNameWhoOrWhat(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args []string
		show string
		msg  string
	}{
		"held by another":      {[]string{"work", "done", "ut-1.1"}, markedTask("ut-1.1", "ws.impl", "utena:approver:owner"), "held by ws.impl, not owner"},
		"already done":         {[]string{"work", "done", "ut-1.1"}, markedTask("ut-1.1", "owner", "utena:approver:owner", "utena:done"), "already done"},
		"approve unmarked":     {[]string{"work", "approve", "ut-1.1"}, markedTask("ut-1.1", "owner", "utena:approver:owner"), "nothing awaits approval"},
		"approve not theirs":   {[]string{"work", "approve", "ut-1.1"}, markedTask("ut-1.1", "owner", "utena:approver:person:ann", "utena:done"), "awaits approval by person:ann, not owner"},
		"send back not theirs": {[]string{"work", "send-back", "ut-1.1", "--reason", "x"}, markedTask("ut-1.1", "owner", "utena:approver:person:ann", "utena:done"), "awaits approval by person:ann"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("children", "[]", "", 0)
			p.shim.ReplyFor("show", list(tc.show), "", 0)

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, 1, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.msg)
			assert.Empty(t, p.writes())
		})
	}
}

func TestWorkApproveAndSendBack_ByTheApprover(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(markedTask("ut-1.1", "ws.impl", "utena:approver:owner", "utena:done")), "", 0)

	code, _, stderr := p.run("work", "send-back", "ut-1.1", "--reason", "add tests")
	assert.Equal(t, 0, code, stderr)
	code, _, stderr = p.run("work", "approve", "ut-1.1", "--reason", "good")
	assert.Equal(t, 0, code, stderr)

	assert.Equal(t, [][]string{
		p.call("owner", "note", "ut-1.1", "--", "Sent back by owner: add tests"),
		p.call("owner", "label", "remove", "ut-1.1", "utena:done"),
		p.call("owner", "close", "ut-1.1", "--force", "--reason=approved by owner: good"),
	}, p.writes())
}

func TestWorkSendBack_NeedsAReasonAndTheVerbsNeedAnID(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	for _, args := range [][]string{{"work", "send-back", "ut-1.1"}, {"work", "done"}, {"work", "approve", "a", "b"}, {"work", "done", "bad id"}, {"work", "approve", "ut-1.1", "--reason", ""}} {
		code, stdout, _ := p.run(args...)
		assert.Equal(t, 2, code, args)
		assert.Empty(t, stdout)
	}
	assert.Empty(t, p.args())
}

func TestWorkClose_StillClosesAndSaysItIsDeprecated(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, _, stderr := p.run("work", "close", "ut-1.1", "--reason", "DONE")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: work close is deprecated: use work done, then work approve\n", stderr)
	assert.Equal(t, [][]string{p.call("owner", "close", "ut-1.1", "--reason=DONE")}, p.writes())
}

func TestWorkLs_AssigneeAndApproverGoToBd(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(markedTask("ut-1.1", "ws.impl", "utena:approver:owner", "utena:done"), markedTask("ut-1.2", "ws.impl", "utena:approver:owner")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--assignee", "ws.impl")
	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "ut-1.2")
	assert.NotContains(t, stdout, "ut-1.1", "a task marked done is off the to-do list")
	code, stdout, stderr = p.run("work", "ls", "--approver", "me", "--state", "done")
	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "ut-1.1")

	assert.Equal(t, [][]string{
		p.call("owner", "list", "--json", "--limit", "100", "--assignee", "ws.impl", "--readonly"),
		p.call("owner", "list", "--json", "--limit", "100", "-l", "utena:approver:owner", "-l", "utena:done", "--readonly"),
	}, p.args())
}

func TestWorkLs_MineIsAssigneeMeWithAWarningButMineReadyIsUntouched(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.Reply("[]", "", 0)

	code, _, stderr := p.run("work", "ls", "--mine")
	assert.Equal(t, 0, code)
	assert.Equal(t, "utena: --mine is now --assignee me\n", stderr)
	code, _, stderr = p.run("work", "ls", "--assignee", "me")
	assert.Equal(t, 0, code)
	assert.Empty(t, stderr)

	args := p.args()
	require.Len(t, args, 2)
	assert.Equal(t, args[0], args[1])

	code, _, stderr = p.run("work", "ls", "--mine", "--state", "ready")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "without an ID the caller must be an agent", "--mine --state ready is still the taker's list")
}

func TestWorkLs_TheNewFiltersAreCheckedBeforeAnyRequest(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	for name, args := range map[string][]string{
		"bad assignee":        {"work", "ls", "--assignee", "bob"},
		"bad approver":        {"work", "watch", "--approver", "ws."},
		"done with sign-off":  {"work", "ls", "--sign-off", "--state", "done"},
		"done with ready":     {"work", "ls", "--state", "done", "--ready"},
		"assignee with ready": {"work", "ls", "--state", "ready", "--assignee", "me"},
		"mine and assignee":   {"work", "ls", "--mine", "--assignee", "me"},
		"assignee sign-off":   {"work", "ls", "--sign-off", "--assignee", "me"},
	} {
		code, stdout, _ := p.run(args...)
		assert.Equal(t, 2, code, name)
		assert.Empty(t, stdout, name)
	}
	assert.Empty(t, p.args())
}

func TestWorkLs_TheDefaultListLeavesOutDoneItemsAndStateDoneFindsThem(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(openList, list(markedTask("ut-1.1", "ws.impl", "utena:approver:owner", "utena:done"), markedTask("ut-1.2", "ws.impl", "utena:approver:owner")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "ut-1.1")
	assert.Contains(t, stdout, "ut-1.2")
}

func TestWorkShow_ShowsTheApproverAndWhoItAwaits(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyFor("show", list(markedTask("ut-1.1", "ws.impl", "utena:approver:person:ann", "utena:done")), "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.1")
	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "approver: person:ann\nawaiting approval by person:ann\nholder: ws.impl\n")
	assert.Contains(t, stdout, "tags: -\n", "the utena: labels are not tags")

	code, stdout, stderr = p.run("work", "show", "ut-1.1", "--json")
	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, `"approver":"person:ann"`)
	assert.Contains(t, stdout, `"done":true`)
	assert.NotContains(t, stdout, "approver_default")

	p.shim.ReplyFor("show", list(markedTask("ut-1.1", "ws.impl")), "", 0)
	code, stdout, stderr = p.run("work", "show", "ut-1.1")
	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "approver: owner (creator)\n")
	assert.NotContains(t, stdout, "awaiting approval")
	code, stdout, _ = p.run("work", "show", "ut-1.1", "--json")
	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, `"approver_default":true`)
}

func TestWorkTag_TheReservedPrefixIsRefused(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, _, stderr := p.run("work", "tag", "ut-1.1", "utena:done")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "must not start with utena:")
	assert.Empty(t, p.args())
}

func TestWorkAssign_PrincipalForms(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args   []string
		show   string
		actors []string
		want   [][]string
	}{
		"a task to an agent": {[]string{"ut-1.2", "ws.impl"}, taskWith("ut-1.2", "open", ""), nil, [][]string{{"ws.impl", "update", "ut-1.2", "--claim"}}},
		"a task to a person": {[]string{"ut-1.2", "person:bob"}, taskWith("ut-1.2", "open", ""), nil, [][]string{{"person:bob", "update", "ut-1.2", "--claim"}}},
		"a task to me":       {[]string{"ut-1.2", "me"}, taskWith("ut-1.2", "open", ""), nil, [][]string{{"owner", "update", "ut-1.2", "--claim"}}},
		"a goal to an agent": {[]string{"ut-1", "ws.impl"}, goalJSON("ut-1", "project:alpha"), nil, [][]string{{"owner", "update", "ut-1", "--assignee", "ws.impl"}}},
		"old -w NAME":        {[]string{"ut-1.2", "impl", "-w", "ws"}, taskWith("ut-1.2", "open", ""), nil, [][]string{{"ws.impl", "update", "ut-1.2", "--claim"}}},
		"old --to":           {[]string{"ut-1.2", "--to", "bob"}, taskWith("ut-1.2", "open", ""), nil, [][]string{{"person:bob", "update", "ut-1.2", "--claim"}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team()
			p.know("bob")
			p.shim.ReplyFor("show", list(tc.show), "", 0)
			p.shim.ReplyFor("update", "", "", 0)

			code, stdout, stderr := p.run(append([]string{"work", "assign"}, tc.args...)...)

			assert.Equal(t, 0, code, stderr)
			assert.Empty(t, stdout)
			var got [][]string
			for _, w := range p.writes() {
				got = append(got, append([]string{w[1]}, w[4:]...))
			}
			assert.Equal(t, tc.want, got)
			if len(tc.args) > 2 && (tc.args[1] == "--to" || tc.args[2] == "-w") {
				assert.Contains(t, stderr, "utena: ")
			} else {
				assert.Empty(t, stderr)
			}
		})
	}
}

func TestWorkAssign_ABadPrincipalIsAUsageErrorAndAGoalToAPersonIsRefused(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()

	for _, args := range [][]string{{"ut-1.2", "bob"}, {"ut-1.2", "person:"}, {"ut-1.2", "WS.impl"}, {"ut-1.2"}, {"ut-1.2", "ws.impl", "-w", "ws"}} {
		code, stdout, _ := p.run(append([]string{"work", "assign"}, args...)...)
		assert.Equal(t, 2, code, args)
		assert.Empty(t, stdout, args)
	}
	assert.Empty(t, p.args())

	p.know("bob")
	p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:alpha")), "", 0)
	code, _, stderr := p.run("work", "assign", "ut-1", "person:bob")
	assert.Equal(t, 1, code, stderr)
	assert.Contains(t, stderr, "it is a goal, not a task")
	assert.Empty(t, p.writes())
}
