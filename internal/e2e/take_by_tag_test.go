package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

// seedTagged makes agent name in workspace ws carrying tags, as agent new --tag does.
func seedTagged(t *testing.T, e *env, name string, tags ...string) {
	t.Helper()
	seedAgent(t, e, "ws", name)
	db := e.Server.DB.Gorm()
	var a model.Agent
	require.NoError(t, db.Joins("JOIN workspaces ON workspaces.id = agents.workspace_id").Where("workspaces.name = ? AND agents.name = ?", "ws", name).First(&a).Error)
	for _, tag := range tags {
		require.NoError(t, db.Create(&model.AgentTag{AgentID: a.ID, Tag: tag}).Error)
	}
}

func scratchFile(t *testing.T, e *env, name string) string {
	t.Helper()
	p := filepath.Join(e.tmp, name)
	require.NoError(t, os.WriteFile(p, []byte("# "+name+"\n"), 0o600))
	return p
}

// openTask is task id under parent, open with no assignee, created by creator, with the labels given;
// after, when set, is a task it waits for, as bd list prints it (no status).
func openTask(id, parent, creator, after string, labels ...string) string {
	deps := ""
	if after != "" {
		deps = `,"dependencies":[{"issue_id":"` + id + `","depends_on_id":"` + after + `","type":"blocks"}]`
	}
	all := append([]string{"project:alpha"}, labels...)
	return `[{"id":"` + id + `","title":"T ` + id + `","status":"open","issue_type":"task","parent":"` + parent + `","created_by":"` + creator + `","labels":[` + quoteAll(all) + `]` + deps + `}]`
}

// attachWorld is the person, handed over, with goal ut-1 given to ws.lead and task ut-1.1 under it,
// approver ws.rev, assigned to ws.impl. It returns the person.
func attachWorld(t *testing.T, e *env) string {
	t.Helper()
	who := handedOver(t, e)
	seedAgent(t, e, "ws", "rev")
	e.Shim.ReplyFor("create", "ut-1\n", "", 0)
	res := e.Run("work", "new", "G", "-p", "alpha")
	require.Equal(t, 0, res.Code, res.Stderr)
	giveLead(t, e, who)
	e.Shim.ReplyFor("create", "ut-1.1\n", "", 0)
	e.Shim.ReplyFor("show", leadGoalJSON("ws.lead", who), "", 0)
	res = e.Run("work", "new", "T", "--parent", "ut-1", "--approver", "ws.rev")
	require.Equal(t, 0, res.Code, res.Stderr)
	e.Shim.ReplyFor("show", openTask("ut-1.1", "ut-1", who, "", "utena:approver:ws.rev"), "", 0)
	res = e.Run("work", "assign", "ut-1.1", "ws.impl")
	require.Equal(t, 0, res.Code, res.Stderr)
	e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.rev"), "", 0)
	e.Shim.ReplyFor("note", "", "", 0)
	return who
}

func init() {
	addEnforce("approver attach: the approver attaches its review and removes only that, may not note, and an agent with neither grant is 20", func(t *testing.T, e *env) {
		attachWorld(t, e)
		review, plan, f := scratchFile(t, e, "review.md"), scratchFile(t, e, "plan.md"), scratchFile(t, e, "f.md")

		asAgentNamed(e, "rev")
		res := e.Run("artifact", "new", "ut-1.1", review)
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("work", "show", "ut-1.1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Regexp(t, `(?m)^review\.md\s+1\s.*\bws\.rev\b`, res.Stdout)
		asPerson(e)
		res = e.Run("grant", "ls", "--to", "ws.rev")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "artifacts:ut-1.1/review.md@1:delete")

		asAgentNamed(e, "rev")
		res = e.Run("artifact", "rm", "ut-1.1", "review.md")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Zero(t, versionsOf(t, e, "ut-1.1", "review.md"))

		// The assignee attaches as before; the approver may not remove that, nor mark the task done, but may note it.
		asAgentNamed(e, "impl")
		res = e.Run("artifact", "new", "ut-1.1", plan)
		require.Equal(t, 0, res.Code, res.Stderr)
		asAgentNamed(e, "rev")
		res = e.Run("artifact", "rm", "ut-1.1", "plan.md")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs artifacts:ut-1.1/plan.md@1:delete")
		assert.Equal(t, 1, versionsOf(t, e, "ut-1.1", "plan.md"))
		expectRefusal(t, e, true, "ws.rev", "done", "work:ut-1.1:work", "work", "done", "ut-1.1")
		res = e.Run("work", "note", "ut-1.1", "x")
		require.Equal(t, 0, res.Code, "the approver may note: %s", res.Stderr)

		// An agent holding nothing on the task.
		asAgentNamed(e, "other")
		res = e.Run("artifact", "new", "ut-1.1", f)
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Equal(t, "utena: artifact new: ws.other may not artifact new work ut-1.1: needs work:ut-1.1:work or work:ut-1.1:approve\n", res.Stderr)
		res = e.Run("work", "show", "ut-1.1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.NotContains(t, res.Stdout, "f.md")
		assert.Zero(t, versionsOf(t, e, "ut-1.1", "f.md"))

		// An agent the person gave approve on the whole project, not named on the task.
		seedAgent(t, e, "ws", "appr")
		asPerson(e)
		newGrant(t, e, "ws.appr", "work:alpha.*:approve")
		asAgentNamed(e, "appr")
		res = e.Run("artifact", "new", "ut-1.1", f)
		require.Equal(t, 0, res.Code, res.Stderr)
	})

	addLog("approver attach: in log an agent with neither grant attaches with one line naming both, and the approver with none", func(t *testing.T, e *env) {
		attachWorld(t, e)
		f := scratchFile(t, e, "f.md")

		asAgentNamed(e, "other")
		before := countRefused(e)
		res := e.Run("artifact", "new", "ut-1.1", f)
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, before+1, countRefused(e))
		lines := refusedLines(e, "artifact new")
		require.Len(t, lines, 1)
		assert.Contains(t, lines[0], "who=ws.other")
		assert.Contains(t, lines[0], "item=ut-1.1")
		assert.Contains(t, lines[0], "work:ut-1.1:work or work:ut-1.1:approve")

		asAgentNamed(e, "rev")
		res = e.Run("artifact", "new", "ut-1.1", f)
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, before+1, countRefused(e), "the approver attaches with no line")
	})

	add("grant check: a ready tagged task no one is assigned is a take by tag line naming the agent it would reach", func(t *testing.T, e *env) {
		who := handedOver(t, e)
		seedTagged(t, e, "i", "implementer")
		seedTagged(t, e, "j", "docs")
		seedTagged(t, e, "k", "ops")
		seedTagged(t, e, "m", "ops")
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)
		res := e.Run("work", "new", "G", "-p", "alpha")
		require.Equal(t, 0, res.Code, res.Stderr)
		giveLead(t, e, who)

		// The lead creates five tasks under G and assigns none of them.
		asAgentNamed(e, "lead")
		e.Shim.ReplyFor("show", leadGoalJSON("ws.lead", who), "", 0)
		for _, c := range []struct {
			id   string
			args []string
		}{
			{"ut-1.1", []string{"--tag", "implementer"}},
			{"ut-1.2", []string{"--tag", "nobody"}},
			{"ut-1.3", []string{"--tag", "ops"}},
			{"ut-1.4", []string{"--tag", "implementer"}},
			{"ut-1.5", nil},
		} {
			e.Shim.ReplyFor("create", c.id+"\n", "", 0)
			res = e.Run(append([]string{"work", "new", "T " + c.id, "--parent", "ut-1"}, c.args...)...)
			require.Equal(t, 0, res.Code, "%s: %s", c.id, res.Stderr)
		}
		// The person creates T6 under a goal given to no workspace.
		asPerson(e)
		e.Shim.ReplyFor("create", "ut-2\n", "", 0)
		res = e.Run("work", "new", "H", "-p", "alpha")
		require.Equal(t, 0, res.Code, res.Stderr)
		e.Shim.ReplyFor("show", goalJSON("ut-2"), "", 0)
		e.Shim.ReplyFor("create", "ut-2.1\n", "", 0)
		res = e.Run("work", "new", "T6", "--parent", "ut-2", "--tag", "implementer")
		require.Equal(t, 0, res.Code, res.Stderr)

		approver := "utena:approver:ws.lead"
		t1 := openTask("ut-1.1", "ut-1", "ws.lead", "", approver, "implementer")
		t2 := openTask("ut-1.2", "ut-1", "ws.lead", "", approver, "nobody")
		t3 := openTask("ut-1.3", "ut-1", "ws.lead", "", approver, "ops")
		t4 := openTask("ut-1.4", "ut-1", "ws.lead", "ut-1.1", approver, "implementer")
		t5 := openTask("ut-1.5", "ut-1", "ws.lead", "", approver)
		t6 := openTask("ut-2.1", "ut-2", who, "", "utena:approver:"+who, "implementer")
		goals := []string{leadGoalJSON("ws.lead", who), `[{"id":"ut-2","title":"H","status":"open","issue_type":"epic","created_by":"` + who + `","labels":["project:alpha"]}]`}
		e.Shim.ReplyFor("list", joinItems(append(goals, t1, t2, t3, t4, t5, t6)...), "", 0)
		e.Shim.ReplyFor("ready", joinItems(t1, t2, t3, t5, t6), "", 0)

		res = e.Run("grant", "check")
		assert.Equal(t, 1, res.Code, res.Stdout+res.Stderr)
		assert.Equal(t, 3, strings.Count(res.Stdout, "take by tag"), res.Stdout)
		line := checkLine(res.Stdout, "ws.i", "take by tag")
		assert.Regexp(t, `^WOULD REFUSE\s+ws\.i\s+take by tag\s+ut-1\.1 has tag implementer and no assignee\s+utena work assign ut-1\.1 ws\.i$`, strings.TrimSpace(line))
		line = checkLine(res.Stdout, "tag:nobody", "take by tag")
		assert.Regexp(t, `^WOULD REFUSE\s+tag:nobody\s+take by tag\s+ut-1\.2 has tag nobody and no assignee\s+utena work assign ut-1\.2 WS\.NAME$`, strings.TrimSpace(line))
		line = checkLine(res.Stdout, "tag:ops", "take by tag")
		assert.Regexp(t, `^WOULD REFUSE\s+tag:ops\s+take by tag\s+ut-1\.3 has tag ops and no assignee\s+utena work assign ut-1\.3 WS\.NAME$`, strings.TrimSpace(line))
		for _, id := range []string{"ut-1.4", "ut-1.5", "ut-2.1"} {
			assert.NotContains(t, res.Stdout, id+" has tag", id)
		}
		assert.Equal(t, 8, strings.Count(res.Stdout, ":approve "), "one approver line for each item, as before: %s", res.Stdout)

		res = e.Run("grant", "check", "--json")
		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `{"principal":"ws.i","grant":"take by tag","why":"ut-1.1 has tag implementer and no assignee","status":"WOULD REFUSE","fix":"utena work assign ut-1.1 ws.i"}`)
		assert.Contains(t, res.Stdout, `{"principal":"tag:nobody","grant":"take by tag","why":"ut-1.2 has tag nobody and no assignee","status":"WOULD REFUSE","fix":"utena work assign ut-1.2 WS.NAME"}`)
		assert.Contains(t, res.Stdout, `{"principal":"tag:ops","grant":"take by tag","why":"ut-1.3 has tag ops and no assignee","status":"WOULD REFUSE","fix":"utena work assign ut-1.3 WS.NAME"}`)

		// The fixes: each task assigned, and the lines are gone.
		e.Shim.ReplyFor("update", "", "", 0)
		for _, a := range [][2]string{{"ut-1.1", "ws.i"}, {"ut-1.2", "ws.j"}, {"ut-1.3", "ws.k"}} {
			e.Shim.ReplyFor("show", openTask(a[0], "ut-1", who, "", approver), "", 0)
			res = e.Run("work", "assign", a[0], a[1])
			require.Equal(t, 0, res.Code, "%v: %s", a, res.Stderr)
		}
		held := func(task, holder string) string {
			return strings.Replace(task, `"status":"open"`, `"status":"in_progress","assignee":"`+holder+`"`, 1)
		}
		e.Shim.ReplyFor("list", joinItems(append(goals, held(t1, "ws.i"), held(t2, "ws.j"), held(t3, "ws.k"), t4, t5, t6)...), "", 0)
		e.Shim.ReplyFor("ready", joinItems(t5, t6), "", 0)
		res = e.Run("grant", "check")
		assert.NotContains(t, res.Stdout, "take by tag", res.Stdout)

		// T1 is closed: T4 no longer waits, and has its line.
		e.Shim.ReplyFor("list", joinItems(append(goals, held(t2, "ws.j"), held(t3, "ws.k"), t4, t5, t6)...), "", 0)
		e.Shim.ReplyFor("ready", joinItems(t4, t5, t6), "", 0)
		res = e.Run("grant", "check")
		assert.Equal(t, 1, strings.Count(res.Stdout, "take by tag"), res.Stdout)
		line = checkLine(res.Stdout, "ws.i", "take by tag")
		assert.Regexp(t, `^WOULD REFUSE\s+ws\.i\s+take by tag\s+ut-1\.4 has tag implementer and no assignee\s+utena work assign ut-1\.4 ws\.i$`, strings.TrimSpace(line))
	})

	addModes("grant check: the take by tag line predicts what log logs and enforce refuses", func(t *testing.T, e *env, enforce bool) {
		who := handedOver(t, e)
		seedTagged(t, e, "i", "implementer")
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)
		res := e.Run("work", "new", "G", "-p", "alpha")
		require.Equal(t, 0, res.Code, res.Stderr)
		giveLead(t, e, who)
		t1 := openTask("ut-1.1", "ut-1", "ws.lead", "", "utena:approver:ws.lead", "implementer")
		e.Shim.ReplyFor("list", joinItems(leadGoalJSON("ws.lead", who), t1), "", 0)
		e.Shim.ReplyFor("ready", t1, "", 0)

		res = e.Run("grant", "check")
		assert.Equal(t, 1, res.Code, res.Stdout+res.Stderr)
		assert.Contains(t, checkLine(res.Stdout, "ws.i", "take by tag"), "utena work assign ut-1.1 ws.i")

		e.Shim.ReplyFor("show", t1, "", 0)
		e.Shim.ReplyFor("update", "", "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)
		asAgentNamed(e, "i")
		before := countRefused(e)
		res = e.Run("work", "take", "ut-1.1")
		if enforce {
			assert.Equal(t, 20, res.Code, res.Stderr)
			assert.Equal(t, "utena: work take: ws.i may not take work ut-1.1: use work assign\n", res.Stderr)
			assert.Equal(t, before, countRefused(e))
			return
		}
		require.Equal(t, 0, res.Code, res.Stderr)
		lines := refusedLines(e, "take")
		require.Len(t, lines, 1)
		assert.Contains(t, lines[0], "who=ws.i")
		assert.Contains(t, lines[0], "item=ut-1.1")
		assert.Contains(t, lines[0], "use work assign")
	})

	addModes("bare take: an agent with a tag runs work take with no ID while a ready tagged task is unassigned; enforce refuses it, log claims with one line; take ID of its assigned task succeeds", func(t *testing.T, e *env, enforce bool) {
		who := handedOver(t, e)
		seedTagged(t, e, "i", "implementer")
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)
		res := e.Run("work", "new", "G", "-p", "alpha")
		require.Equal(t, 0, res.Code, res.Stderr)
		giveLead(t, e, who)
		e.Shim.ReplyFor("update", "", "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("list", leadGoalJSON("ws.lead", who), "", 0)
		e.Shim.ReplyFor("ready", approvalTask("ut-1.1", "ws.i", "utena:approver:ws.lead", "implementer"), "", 0)

		claims := func() int {
			n := 0
			for _, c := range e.BdCalls() {
				for _, a := range c {
					if a == "--claim" {
						n++
					}
				}
			}
			return n
		}
		asAgentNamed(e, "i")
		before, claimed := countRefused(e), claims()
		res = e.Run("work", "take")
		if enforce {
			assert.Equal(t, 20, res.Code, res.Stderr)
			assert.Equal(t, "utena: work take: ws.i may not take work: use work assign\n", res.Stderr)
			assert.Empty(t, res.Stdout)
			assert.Equal(t, claimed, claims(), "a refused take claims nothing")
			assert.Equal(t, before, countRefused(e), "enforce logs no would-be line")
		} else {
			require.Equal(t, 0, res.Code, res.Stderr)
			assert.Contains(t, res.Stdout, "ut-1.1")
			assert.Equal(t, claimed+1, claims(), "log claims as before")
			assert.Equal(t, before+1, countRefused(e))
			lines := refusedLines(e, "take")
			require.Len(t, lines, 1)
			assert.Contains(t, lines[0], "who=ws.i")
			assert.Contains(t, lines[0], "use work assign")
		}

		// The person assigns ut-1.2 to the agent; the agent takes it by ID with no check refusing or logging.
		asPerson(e)
		e.Shim.ReplyWhen([]string{"show", "ut-1.2"}, openTask("ut-1.2", "ut-1", "ws.lead", "", "utena:approver:ws.lead", "implementer"), "", 0)
		res = e.Run("work", "assign", "ut-1.2", "ws.i")
		require.Equal(t, 0, res.Code, res.Stderr)
		e.Shim.ReplyWhen([]string{"show", "ut-1.2"}, approvalTask("ut-1.2", "ws.i", "utena:approver:ws.lead", "implementer"), "", 0)
		asAgentNamed(e, "i")
		before = countRefused(e)
		res = e.Run("work", "take", "ut-1.2")
		require.Equal(t, 0, res.Code, res.Stderr)
		calls := e.BdCalls()
		assert.Equal(t, e.BdCall("ws.i", "update", "ut-1.2", "--claim"), calls[len(calls)-1])
		assert.Equal(t, before, countRefused(e))
	})
}
