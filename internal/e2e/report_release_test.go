package e2e

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

// checkLine is the line of a grant check report for principal and grant, or "".
func checkLine(out, principal, grant string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, principal+" ") && strings.Contains(l, grant+" ") {
			return l
		}
	}
	return ""
}

func leadGoalJSON(assignee, creator string) string {
	return `[{"id":"ut-1","title":"G","status":"open","issue_type":"epic","assignee":"` + assignee + `","created_by":"` + creator + `","labels":["project:alpha"]}]`
}

// giveLead is the person giving goal ut-1 to workspace ws and its agent lead.
func giveLead(t *testing.T, e *env, who string) {
	t.Helper()
	seedAgent(t, e, "ws", "lead")
	asPerson(e)
	e.Shim.ReplyFor("show", leadGoalJSON("", who), "", 0)
	e.Shim.ReplyFor("update", "", "", 0)
	res := e.Run("work", "assign", "ut-1", "ws.lead")
	require.Equal(t, 0, res.Code, res.Stderr)
}

func init() {
	addModes("grant check: the lead of a goal needs create and work under it, and the fix lines clear them", func(t *testing.T, e *env, enforce bool) {
		who := handedOver(t, e)
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)
		res := e.Run("work", "new", "G", "-p", "alpha")
		require.Equal(t, 0, res.Code, res.Stderr)
		giveLead(t, e, who)

		// The lead creates T under G with a grant for it only, as delegation alone would not leave a report line.
		holdWork(t, e, "ws.lead", "ut-1.*", "create")
		asAgentNamed(e, "lead")
		e.Shim.ReplyFor("create", "ut-1.1\n", "", 0)
		e.Shim.ReplyFor("show", leadGoalJSON("ws.lead", who), "", 0)
		res = e.Run("work", "new", "T", "--parent", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)
		require.NoError(t, e.Server.DB.Gorm().Where("principal = ? AND scope = ?", "ws.lead", "ut-1.*").Delete(&model.Grant{}).Error)

		e.Shim.ReplyFor("list", joinItems(
			leadGoalJSON("ws.lead", who),
			`[{"id":"ut-1.1","title":"T","status":"open","issue_type":"task","parent":"ut-1","created_by":"ws.lead","labels":["utena:approver:ws.lead"]}]`,
		), "", 0)
		asPerson(e)
		res = e.Run("grant", "check")
		assert.Equal(t, 1, res.Code, res.Stdout+res.Stderr)
		create := checkLine(res.Stdout, "ws.lead", "work:ut-1.*:create")
		assert.True(t, strings.HasPrefix(create, "WOULD REFUSE"), res.Stdout)
		assert.Contains(t, create, "lead of ut-1: creates its tasks, created ut-1.1 under ut-1")
		assert.True(t, strings.HasSuffix(create, "utena grant new ws.lead 'work:ut-1.*:create'"), create)
		notes := checkLine(res.Stdout, "ws.lead", "work:ut-1.*:work")
		assert.True(t, strings.HasPrefix(notes, "WOULD REFUSE"), res.Stdout)
		assert.Contains(t, notes, "lead of ut-1: writes its tasks' notes")
		assert.True(t, strings.HasSuffix(notes, "utena grant new ws.lead 'work:ut-1.*:work'"), notes)
		assert.NotContains(t, res.Stdout, ".*.*")
		assert.Equal(t, 2, strings.Count(res.Stdout, "WOULD REFUSE"), res.Stdout)

		res = e.Run("grant", "check", "--json")
		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"grant":"work:ut-1.*:create","why":"lead of ut-1: creates its tasks, created ut-1.1 under ut-1","status":"WOULD REFUSE","fix":"utena grant new ws.lead 'work:ut-1.*:create'"`)
		assert.Contains(t, res.Stdout, `"grant":"work:ut-1.*:work","why":"lead of ut-1: writes its tasks' notes","status":"WOULD REFUSE","fix":"utena grant new ws.lead 'work:ut-1.*:work'"`)

		e.Shim.ReplyFor("show", leadGoalJSON("ws.lead", who), "", 0)
		newGrant(t, e, "ws.lead", "work:ut-1.*:create")
		newGrant(t, e, "ws.lead", "work:ut-1.*:work")
		res = e.Run("grant", "check")
		assert.Equal(t, 0, res.Code, res.Stdout+res.Stderr)
		assert.True(t, strings.HasPrefix(checkLine(res.Stdout, "ws.lead", "work:ut-1.*:create"), "ok"), res.Stdout)
		assert.True(t, strings.HasPrefix(checkLine(res.Stdout, "ws.lead", "work:ut-1.*:work"), "ok"), res.Stdout)
		res = e.Run("grant", "check", "--json")
		assert.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"grant":"work:ut-1.*:create","why":"lead of ut-1: creates its tasks, created ut-1.1 under ut-1","status":"ok"`)
		assert.Contains(t, res.Stdout, `"grant":"work:ut-1.*:work","why":"lead of ut-1: writes its tasks' notes","status":"ok"`)
	})

	add("grant check: a creator under a task it neither leads nor created needs create under that task", func(t *testing.T, e *env) {
		who := handedOver(t, e)
		e.Shim.ReplyFor("list", joinItems(
			leadGoalJSON("", who),
			`[{"id":"ut-1.1","title":"S","status":"open","issue_type":"task","parent":"ut-1","created_by":"`+who+`","labels":["utena:approver:`+who+`"]}]`,
			`[{"id":"ut-1.1.1","title":"X","status":"open","issue_type":"task","parent":"ut-1.1","created_by":"ws.other","labels":["utena:approver:`+who+`"]}]`,
		), "", 0)
		res := e.Run("grant", "check")
		assert.Equal(t, 1, res.Code, res.Stdout+res.Stderr)
		line := checkLine(res.Stdout, "ws.other", "work:ut-1.1.*:create")
		assert.True(t, strings.HasPrefix(line, "WOULD REFUSE"), res.Stdout)
		assert.Contains(t, line, "created ut-1.1.1 under ut-1.1")
		assert.True(t, strings.HasSuffix(line, "utena grant new ws.other 'work:ut-1.1.*:create'"), line)
	})

	addModes("lead and release: the lead creates and notes under its goal, the holder releases with work, anyone else needs manage", func(t *testing.T, e *env, enforce bool) {
		who := handedOver(t, e)
		giveLead(t, e, who)
		holdWork(t, e, "ws.lead", "ut-1.*", "create", "work")
		for _, v := range []string{"update", "close", "label", "note", "unclaim"} {
			e.Shim.ReplyFor(v, "", "", 0)
		}
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("list", "[]", "", 0)
		task := approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.lead")
		ok := func(args ...string) {
			t.Helper()
			before := countRefused(e)
			res := e.Run(args...)
			require.Equal(t, 0, res.Code, "%v: %s", args, res.Stderr)
			assert.Equal(t, before, countRefused(e), "%v: no line", args)
		}

		// The lead creates under its goal and notes the task it gave to ws.impl.
		asAgentNamed(e, "lead")
		e.Shim.ReplyFor("create", "ut-1.2\n", "", 0)
		e.Shim.ReplyFor("show", leadGoalJSON("ws.lead", who), "", 0)
		ok("work", "new", "T2", "--parent", "ut-1")
		e.Shim.ReplyFor("show", task, "", 0)
		ok("work", "note", "ut-1.1", "the brief")

		// ws.impl, assigned it, marks it done; a third agent may not note it.
		holdWork(t, e, "ws.impl", "ut-1.1")
		asAgentNamed(e, "impl")
		ok("work", "done", "ut-1.1")
		asAgentNamed(e, "other")
		expectRefusal(t, e, enforce, "ws.other", "note", "work:ut-1.1:work", "work", "note", "ut-1.1", "not mine")

		// An agent holding nothing on the task may not release it; in log it is refused by state as on next.
		res := expectRefusal(t, e, enforce, "ws.other", "release", "work:ut-1.1:manage", "work", "release", "ut-1.1")
		if !enforce {
			assert.Equal(t, 1, res.Code, res.Stderr)
			assert.Contains(t, res.Stderr, "ask whoever manages it to run work unassign")
		}
		// The person, holding manage, is refused by state.
		asPerson(e)
		before := countRefused(e)
		res = e.Run("work", "release", "ut-1.1")
		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "is held by ws.impl")
		assert.Equal(t, before, countRefused(e))

		// The holder gives its task back with work alone, and its work grant goes.
		res = e.Run("grant", "ls", "--to", "ws.impl")
		require.Equal(t, 0, res.Code, res.Stderr)
		require.Contains(t, res.Stdout, "work:ut-1.1:work")
		asAgentNamed(e, "impl")
		writes := len(bdWrites(e))
		ok("work", "release", "ut-1.1")
		assert.Greater(t, len(bdWrites(e)), writes, "the release is written")
		asPerson(e)
		res = e.Run("grant", "ls", "--to", "ws.impl")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.NotContains(t, res.Stdout, "work:ut-1.1:work")

		// The lead gives back the goal it holds, with no held task under it.
		asAgentNamed(e, "lead")
		e.Shim.ReplyFor("show", leadGoalJSON("ws.lead", who), "", 0)
		ok("work", "release", "ut-1")
		if enforce {
			assert.Zero(t, countRefused(e))
		}
	})
}
