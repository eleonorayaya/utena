package e2e

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

// expectRefusal runs args as who and checks what the mode does with a missing grant: in enforce exit 20
// naming the need and no bd write, in log the request goes on (not 20) and the server logs one line.
func expectRefusal(t *testing.T, e *env, enforce bool, who, verb, need string, args ...string) Result {
	t.Helper()
	before, writes := countRefused(e), len(bdWrites(e))
	res := e.Run(args...)
	if enforce {
		assert.Equal(t, 20, res.Code, "%v: %s", args, res.Stderr)
		assert.Contains(t, res.Stderr, who+" may not "+verb, "%v", args)
		assert.Contains(t, res.Stderr, "needs "+need, "%v", args)
		assert.Equal(t, before, countRefused(e), "%v: enforce logs no would-be line", args)
		assert.Len(t, bdWrites(e), writes, "%v: a refused call writes nothing", args)
		return res
	}
	assert.NotEqual(t, 20, res.Code, "%v: log refuses nothing: %s", args, res.Stderr)
	assert.Equal(t, before+1, countRefused(e), "%v: one line", args)
	lines := strings.Split(e.Log.String(), "\n")
	var last string
	for _, l := range lines {
		if strings.Contains(l, wouldRefuse) {
			last = l
		}
	}
	assert.Contains(t, last, "who="+who, "%v", args)
	assert.True(t, strings.Contains(last, "verb="+verb+" ") || strings.Contains(last, "verb=\""+verb+"\""), "%v: %s", args, last)
	assert.Contains(t, last, need, "%v", args)
	return res
}

// withoutGrants takes every grant from principal, so it is refused like any grantless caller.
func withoutGrants(t *testing.T, e *env, principal string) {
	t.Helper()
	require.NoError(t, e.Server.DB.Gorm().Where("principal = ?", principal).Delete(&model.Grant{}).Error)
}

func goalJSON(id string) string {
	return `[{"id":"` + id + `","title":"G","status":"open","issue_type":"epic","created_by":"owner","labels":["project:alpha"]}]`
}

func init() {
	addModes("manage checks: a grantless agent is logged in log and refused with 20 in enforce on every create and manage verb", func(t *testing.T, e *env, enforce bool) {
		handedOver(t, e)
		e.Project("beta")
		asAgentNamed(e, "other")
		e.Shim.ReplyFor("create", "ut-2\n", "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("update", "", "", 0)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", ""), "", 0)
		who := "ws.other"

		expectRefusal(t, e, enforce, who, "create", "work:alpha:create", "work", "new", "G", "-p", "alpha")
		expectRefusal(t, e, enforce, who, "create", "work:ut-1.*:create", "work", "new", "T", "--parent", "ut-1")
		for _, args := range [][]string{
			{"--title", "Renamed"},
			{"--link", "https://example.com/a"},
			{"--no-link", "https://example.com/a"},
			{"--after", "ut-1.2"},
			{"--no-after", "ut-1.2"},
		} {
			expectRefusal(t, e, enforce, who, "edit", "work:ut-1.1:manage", append([]string{"work", "edit", "ut-1.1"}, args...)...)
		}
		expectRefusal(t, e, enforce, who, "release", "work:ut-1.1:manage", "work", "release", "ut-1.1")
		expectRefusal(t, e, enforce, who, "unassign", "work:ut-1.1:manage", "work", "unassign", "ut-1.1")
		expectRefusal(t, e, enforce, who, "cancel", "work:ut-1.1:manage", "work", "cancel", "ut-1.1", "--reason", "superseded")
		e.Shim.ReplyFor("show", goalJSON("ut-1"), "", 0)
		expectRefusal(t, e, enforce, who, "move", "work:ut-1:manage", "work", "move", "ut-1", "-p", "beta")

		// work assign sends the session identity like every other verb: the grantless agent is refused, to an agent and to me.
		expectRefusal(t, e, enforce, who, "assign", "work:ut-1.1:manage", "work", "assign", "ut-1.1", "ws.impl")
		expectRefusal(t, e, enforce, who, "assign", "work:ut-1.1:manage", "work", "assign", "ut-1.1", "me")
		// A person with no grants is refused too.
		person := osActor(t)
		withoutGrants(t, e, person)
		asPerson(e)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", ""), "", 0)
		expectRefusal(t, e, enforce, person, "assign", "work:ut-1.1:manage", "work", "assign", "ut-1.1", "ws.impl")
		expectRefusal(t, e, enforce, person, "assign", "work:ut-1.1:manage", "work", "assign", "ut-1.1", "me")
		if enforce {
			assert.Zero(t, countRefused(e))
		}
	})

	addEnforce("manage checks: the project's creator does each verb, and an agent holds only what it was given", func(t *testing.T, e *env) {
		who := handedOver(t, e)
		e.Project("beta")
		e.Shim.ReplyFor("create", "ut-2\n", "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("update", "", "", 0)
		e.Shim.ReplyFor("close", "", "", 0)

		ok := func(args ...string) {
			t.Helper()
			res := e.Run(args...)
			require.Equal(t, 0, res.Code, "%v: %s", args, res.Stderr)
		}
		ok("work", "new", "G", "-p", "alpha")
		e.Shim.ReplyFor("show", goalJSON("ut-1"), "", 0)
		ok("work", "new", "T", "--parent", "ut-1")
		e.Shim.ReplyFor("show", `[{"id":"ut-1.1","title":"T","status":"open","issue_type":"task","parent":"ut-1","created_by":"owner","labels":["project:alpha"]}]`, "", 0)
		ok("work", "edit", "ut-1.1", "--title", "Renamed")
		ok("work", "edit", "ut-1.1", "--link", "https://example.com/a")
		ok("work", "edit", "ut-1.1", "--no-link", "https://example.com/a")
		ok("work", "edit", "ut-1.1", "--after", "ut-1.2")
		ok("work", "edit", "ut-1.1", "--no-after", "ut-1.2")
		ok("work", "assign", "ut-1.1", "ws.impl")
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl"), "", 0)
		ok("work", "unassign", "ut-1.1")
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", who), "", 0)
		ok("work", "release", "ut-1.1")
		ok("work", "cancel", "ut-1.1", "--reason", "superseded")
		e.Shim.ReplyFor("show", goalJSON("ut-1"), "", 0)
		ok("work", "move", "ut-1", "-p", "beta")

		// An agent given only work:ut-1.*:create can create under ut-1 and is refused on edit of the result.
		e.Shim.ReplyFor("show", `[{"id":"ut-1","title":"G","status":"open","issue_type":"epic","created_by":"owner","labels":["project:alpha"]}]`, "", 0)
		ok("grant", "new", "ws.other", "work:ut-1.*:create")
		asAgentNamed(e, "other")
		e.Shim.ReplyFor("create", "ut-1.3\n", "", 0)
		ok("work", "new", "T2", "--parent", "ut-1")
		// What it created it manages (PR 2); a task it did not create is not its to edit.
		e.Shim.ReplyFor("show", approvalTask("ut-1.3", ""), "", 0)
		ok("work", "edit", "ut-1.3", "--title", "Mine")
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", ""), "", 0)
		res := e.Run("work", "edit", "ut-1.1", "--title", "Not mine")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs work:ut-1.1:manage")
		res = e.Run("work", "new", "T3", "--parent", "ut-9")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs work:ut-9.*:create")
	})

	addEnforce("manage checks: a goal held by another is closed by its holder or by whoever manages it, and a task only by its holder", func(t *testing.T, e *env) {
		handedOver(t, e)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("close", "", "", 0)
		held := `[{"id":"ut-1","title":"G","status":"in_progress","issue_type":"epic","assignee":"ws.impl","created_by":"owner","labels":["project:alpha"]}]`
		e.Shim.ReplyFor("show", held, "", 0)

		asAgentNamed(e, "other")
		res := e.Run("work", "done", "ut-1")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs work:ut-1:manage")

		asPerson(e)
		res = e.Run("work", "done", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)

		holdWork(t, e, "ws.impl", "ut-1", "work")
		asAgent(e)
		res = e.Run("work", "done", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)

		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl"), "", 0)
		asPerson(e)
		res = e.Run("work", "done", "ut-1.1")
		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "only its assignee can mark it done")
	})

	addEnforce("manage checks: after needs manage on the edited item only, and move needs create on the target", func(t *testing.T, e *env) {
		handedOver(t, e)
		e.Project("beta")
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("update", "", "", 0)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", ""), "", 0)
		holdWork(t, e, "ws.other", "ut-1.1", "manage")
		asAgentNamed(e, "other")

		res := e.Run("work", "edit", "ut-1.1", "--after", "ut-1.2")
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("work", "edit", "ut-1.2", "--after", "ut-1.1")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs work:ut-1.2:manage")

		holdWork(t, e, "ws.other", "ut-1", "manage")
		e.Shim.ReplyFor("show", goalJSON("ut-1"), "", 0)
		before := len(bdWrites(e))
		res = e.Run("work", "move", "ut-1", "-p", "beta")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs work:beta:create")
		assert.Len(t, bdWrites(e), before)
	})

	addModes("lifecycle checks: close in each form, tag, wait, pause, resume and send-back", func(t *testing.T, e *env, enforce bool) {
		who := handedOver(t, e)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("update", "", "", 0)
		e.Shim.ReplyFor("create", "ut-1.9\n", "", 0)
		asAgentNamed(e, "other")
		agent := "ws.other"
		marked := approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.impl", "utena:done")
		unmarkedNone := approvalTask("ut-1.1", "ws.impl", "utena:approver:none")
		unmarkedApprover := approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.impl")

		e.Shim.ReplyFor("show", marked, "", 0)
		expectRefusal(t, e, enforce, agent, "close", "work:ut-1.1:approve", "work", "close", "ut-1.1")
		e.Shim.ReplyFor("show", unmarkedNone, "", 0)
		expectRefusal(t, e, enforce, agent, "close", "work:ut-1.1:work", "work", "close", "ut-1.1")
		e.Shim.ReplyFor("show", unmarkedApprover, "", 0)
		expectRefusal(t, e, enforce, agent, "close", "work:ut-1.1:approve", "work", "close", "ut-1.1")

		e.Shim.ReplyFor("show", unmarkedApprover, "", 0)
		expectRefusal(t, e, enforce, agent, "tag", "work:ut-1.1:work", "work", "tag", "ut-1.1", "urgent")
		expectRefusal(t, e, enforce, agent, "wait", "work:ut-1.1:work", "work", "wait", "ut-1.1", "the vendor")
		expectRefusal(t, e, enforce, agent, "pause", "work:ut-1.1:work", "work", "pause", "ut-1.1", "hold on")
		expectRefusal(t, e, enforce, agent, "resume", "work:ut-1.1:work", "work", "resume", "ut-1.1")
		e.Shim.ReplyFor("show", marked, "", 0)
		expectRefusal(t, e, enforce, agent, "send-back", "work:ut-1.1:approve", "work", "send-back", "ut-1.1", "--reason", "redo")

		// A person with no grants is refused --force by manage; an agent is told it is for a person.
		withoutGrants(t, e, who)
		asPerson(e)
		e.Shim.ReplyFor("show", unmarkedApprover, "", 0)
		expectRefusal(t, e, enforce, who, "close --force", "work:ut-1.1:manage", "work", "close", "ut-1.1", "--force")

		// With the grants of the form each asks for, none is refused and none is logged.
		holdWork(t, e, who, "ut-1.1", "work", "approve", "manage")
		before := countRefused(e)
		for _, show := range []string{marked, unmarkedNone, unmarkedApprover} {
			e.Shim.ReplyFor("show", show, "", 0)
			res := e.Run("work", "close", "ut-1.1")
			assert.NotEqual(t, 20, res.Code, res.Stderr)
		}
		e.Shim.ReplyFor("show", unmarkedApprover, "", 0)
		for _, args := range [][]string{{"work", "tag", "ut-1.1", "urgent"}, {"work", "wait", "ut-1.1", "the vendor"}, {"work", "pause", "ut-1.1", "hold on"}, {"work", "resume", "ut-1.1"}, {"work", "close", "ut-1.1", "--force"}} {
			res := e.Run(args...)
			assert.NotEqual(t, 20, res.Code, "%v: %s", args, res.Stderr)
		}
		e.Shim.ReplyFor("show", marked, "", 0)
		res := e.Run("work", "send-back", "ut-1.1", "--reason", "redo")
		assert.NotEqual(t, 20, res.Code, res.Stderr)
		assert.Equal(t, before, countRefused(e), "a caller who holds the grants gets no line")
	})

	addModes("grant check: the handed-over person's create lines", func(t *testing.T, e *env, enforce bool) {
		who := handedOver(t, e)
		e.Project("beta")
		require.NoError(t, e.Server.DB.Gorm().Where("principal = ? AND scope LIKE ?", who, "beta%").Delete(&model.Grant{}).Error)
		e.Shim.ReplyFor("list", "[]", "", 0)

		res := e.Run("grant", "check")
		assert.Equal(t, 1, res.Code, res.Stdout+res.Stderr)
		var alpha, beta string
		for _, l := range strings.Split(res.Stdout, "\n") {
			switch {
			case strings.Contains(l, "work:alpha:create"):
				alpha = l
			case strings.Contains(l, "work:beta:create"):
				beta = l
			}
		}
		assert.True(t, strings.HasPrefix(alpha, "ok"), res.Stdout)
		assert.True(t, strings.HasPrefix(beta, "WOULD REFUSE"), res.Stdout)
		assert.Contains(t, beta, "utena grant new "+who+" 'work:beta.*:create'")

		res = e.Run("grant", "check", "--json")
		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"grant":"work:beta:create"`)
		assert.Contains(t, res.Stdout, `"status":"WOULD REFUSE"`)

		require.NoError(t, e.Server.DB.Gorm().Create(&model.Grant{Principal: who, Resource: "work", Scope: "beta.*", Action: "create", Source: model.GrantEvent}).Error)
		res = e.Run("grant", "check")
		assert.Equal(t, 0, res.Code, res.Stdout+res.Stderr)
		assert.NotContains(t, res.Stdout, "WOULD REFUSE")
	})
}
