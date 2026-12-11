package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/testsupport"
)

const wouldRefuse = "permission would be refused"

var bdWriteVerbs = []string{"note", "label", "close", "update", "create", "gate", "unclaim", "claim"}

func bdWrites(e *env) [][]string {
	var out [][]string
	for _, c := range e.BdCalls() {
		for _, v := range bdWriteVerbs {
			if c[4] == v {
				out = append(out, c)
			}
		}
	}
	return out
}

// refusedLines are the server's "would be refused" lines for verb.
func refusedLines(e *env, verb string) []string {
	var out []string
	for _, l := range strings.Split(e.Log.String(), "\n") {
		if strings.Contains(l, wouldRefuse) && (strings.Contains(l, "verb="+verb+" ") || strings.Contains(l, "verb=\""+verb+"\" ")) {
			out = append(out, l)
		}
	}
	return out
}

func countRefused(e *env) int { return strings.Count(e.Log.String(), wouldRefuse) }

func addEnforce(name string, run func(t *testing.T, e *env)) {
	casesMu.Lock()
	defer casesMu.Unlock()
	cases = append(cases, testCase{name: name, settings: testsupport.Settings{Permissions: "enforce"}, run: run})
}

func asAgentNamed(e *env, name string) {
	e.Env("UTENA_WORKSPACE", "ws")
	e.Env("UTENA_AGENT", name)
}

func versionsOf(t *testing.T, e *env, item, name string) int {
	t.Helper()
	var n int64
	require.NoError(t, e.Server.DB.Gorm().Raw("SELECT count(*) FROM artifact_versions v JOIN artifacts a ON a.id = v.artifact_id WHERE a.item = ? AND a.name = ?", item, name).Scan(&n).Error)
	return int(n)
}

func planFile(t *testing.T, e *env) string {
	t.Helper()
	p := filepath.Join(e.tmp, "plan.md")
	require.NoError(t, os.WriteFile(p, []byte("# Plan\n"), 0o600))
	return p
}

func init() {
	addModes("checks: a grantless agent is logged in log mode and refused with 20 in enforce, and nothing is written when refused", func(t *testing.T, e *env, enforce bool) {
		handedOver(t, e)
		plan := planFile(t, e)
		asAgentNamed(e, "other")
		held := approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.impl")
		marked := approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.impl", "utena:done")
		e.Shim.ReplyFor("children", "[]", "", 0)

		type step struct {
			verb    string
			show    string
			args    []string
			logCode int
			logText string
			need    string
		}
		steps := []step{
			{"done", held, []string{"work", "done", "ut-1.1"}, 1, "held by ws.impl, not ws.other", "work:ut-1.1:work"},
			{"approve", marked, []string{"work", "approve", "ut-1.1"}, 1, "awaits approval by ws.impl", "work:ut-1.1:approve"},
			{"note", held, []string{"work", "note", "ut-1.1", "hello"}, 0, "", "work:ut-1.1:work"},
			{"take", approvalTask("ut-1.3", ""), []string{"work", "take", "ut-1.3"}, 1, "not in a goal given to workspace ws", "use work assign"},
		}
		for _, s := range steps {
			e.Shim.ReplyFor("show", s.show, "", 0)
			res := e.Run(s.args...)
			if enforce {
				assert.Equal(t, 20, res.Code, "%s: %s", s.verb, res.Stderr)
				assert.Contains(t, res.Stderr, "ws.other may not "+s.verb)
				assert.Contains(t, res.Stderr, s.need)
				assert.Empty(t, refusedLines(e, s.verb))
			} else {
				assert.Equal(t, s.logCode, res.Code, "%s: %s", s.verb, res.Stderr)
				assert.Contains(t, res.Stderr, s.logText)
				lines := refusedLines(e, s.verb)
				require.Len(t, lines, 1, s.verb)
				assert.Contains(t, lines[0], "who=ws.other")
				assert.Contains(t, lines[0], "item=ut-1.")
				assert.Contains(t, lines[0], s.need)
			}
		}
		if enforce {
			assert.Empty(t, bdWrites(e), "a refused call writes nothing")
		}

		// ws.impl holds the item: it attaches an artifact without a line, and ws.other cannot remove it.
		holdWork(t, e, "ws.impl", "ut-1.1")
		e.Shim.ReplyFor("show", held, "", 0)
		asAgentNamed(e, "impl")
		before := countRefused(e)
		res := e.Run("artifact", "new", "ut-1.1", plan)
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("work", "note", "ut-1.1", "from the holder")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, before, countRefused(e), "a caller who holds the grants gets no line")

		asAgentNamed(e, "other")
		res = e.Run("artifact", "rm", "ut-1.1", "plan.md")
		assert.Equal(t, 1, versionsOf(t, e, "ut-1.1", "plan.md"), "the artifact stays")
		if enforce {
			assert.Equal(t, 20, res.Code, res.Stderr)
			assert.Contains(t, res.Stderr, "needs artifacts:ut-1.1/plan.md@1:delete")
		} else {
			assert.Equal(t, 2, res.Code, res.Stderr)
			lines := refusedLines(e, "artifact rm")
			require.Len(t, lines, 1)
			assert.Contains(t, lines[0], "artifacts:ut-1.1/plan.md@1:delete")
		}
	})

	add("checks: with no permissions setting the server enforces: a grantless agent's note exits 20 and writes nothing", func(t *testing.T, e *env) {
		handedOver(t, e)
		asAgentNamed(e, "other")
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.impl"), "", 0)
		res := e.Run("work", "note", "ut-1.1", "hello")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "ws.other may not note")
		assert.Contains(t, res.Stderr, "work:ut-1.1:work")
		assert.Empty(t, bdWrites(e), "a refused call writes nothing")
		assert.Zero(t, countRefused(e), "enforce logs no would-be line")
	})

	addEnforce("checks: in enforce the holders succeed, grants rather than the approver label decide approval, and artifacts go by version", func(t *testing.T, e *env) {
		who := handedOver(t, e)
		plan := planFile(t, e)
		e.Shim.ReplyFor("children", "[]", "", 0)

		// The person holds work:alpha.* from the hand-over and attached the artifact itself.
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", who, "utena:approver:ws.other"), "", 0)
		for _, args := range [][]string{{"work", "note", "ut-1.1", "x"}, {"artifact", "new", "ut-1.1", plan}, {"artifact", "rm", "ut-1.1", "plan.md"}, {"work", "done", "ut-1.1"}} {
			res := e.Run(args...)
			require.Equal(t, 0, res.Code, "%v: %s", args, res.Stderr)
		}
		assert.Zero(t, versionsOf(t, e, "ut-1.1", "plan.md"))

		// An agent assigned the task marks it done; it may not approve it; the project's person, not named, may.
		holdWork(t, e, "ws.impl", "ut-1.1")
		asAgent(e)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.other"), "", 0)
		res := e.Run("work", "done", "ut-1.1")
		require.Equal(t, 0, res.Code, res.Stderr)
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.impl", "utena:approver:ws.other", "utena:done"), "", 0)
		res = e.Run("work", "approve", "ut-1.1")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs work:ut-1.1:approve")
		asPerson(e)
		before := len(bdWrites(e))
		res = e.Run("work", "approve", "ut-1.1")
		require.Equal(t, 0, res.Code, res.Stderr)
		writes := bdWrites(e)
		require.Greater(t, len(writes), before)
		assert.Equal(t, "close", writes[len(writes)-1][4])

		// Artifacts: a version only its attacher may remove, and a two-version remove is all or nothing.
		e.Shim.ReplyFor("show", approvalTask("ut-1.2", "ws.impl", "utena:approver:ws.other"), "", 0)
		holdWork(t, e, "ws.impl", "ut-1.2")
		holdWork(t, e, "ws.other", "ut-1.2")
		asAgentNamed(e, "impl")
		require.Equal(t, 0, e.Run("artifact", "new", "ut-1.2", plan).Code)
		asAgentNamed(e, "other")
		require.Equal(t, 0, e.Run("artifact", "new", "ut-1.2", plan).Code)
		asAgentNamed(e, "impl")
		res = e.Run("artifact", "rm", "ut-1.2", "plan.md")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "artifacts:ut-1.2/plan.md@2:delete")
		assert.Equal(t, 2, versionsOf(t, e, "ut-1.2", "plan.md"), "both versions remain")
		res = e.Run("artifact", "rm", "ut-1.2", "plan.md@1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, 1, versionsOf(t, e, "ut-1.2", "plan.md"))
	})

	addEnforce("checks: an unknown id exits 3 and a closed item exits 1 only for a holder", func(t *testing.T, e *env) {
		handedOver(t, e)
		asAgentNamed(e, "other")
		e.Shim.ReplyFor("show", "", "Error: no issue found matching \"ut-9\"", 1)
		res := e.Run("work", "note", "ut-9", "x")
		assert.Equal(t, 3, res.Code, res.Stderr)

		closed := `[{"id":"ut-1.1","title":"T","status":"closed","issue_type":"task","assignee":"ws.impl","parent":"ut-1","created_by":"owner","labels":["project:alpha"]}]`
		e.Shim.ReplyFor("show", closed, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)
		res = e.Run("work", "done", "ut-1.1")
		assert.Equal(t, 20, res.Code, res.Stderr)

		holdWork(t, e, "ws.other", "ut-1.1")
		res = e.Run("work", "done", "ut-1.1")
		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "is closed")
		assert.Empty(t, bdWrites(e))
	})

	add("grant check: an item held by an agent is ok, one an agent created is WOULD REFUSE with its fix, and the fix clears it", func(t *testing.T, e *env) {
		who := handedOver(t, e)
		list := joinItems(
			`[{"id":"ut-1.1","title":"A","status":"in_progress","issue_type":"task","assignee":"ws.impl","parent":"ut-1","created_by":"`+who+`","labels":["project:alpha","utena:approver:`+who+`"]}]`,
			`[{"id":"ut-1.2","title":"B","status":"open","issue_type":"task","parent":"ut-1","created_by":"ws.other","labels":["project:alpha","utena:approver:`+who+`"]}]`,
		)
		holdWork(t, e, "ws.impl", "ut-1.1")
		e.Shim.ReplyFor("list", list, "", 0)
		e.Shim.ReplyFor("show", approvalTask("ut-1.2", ""), "", 0)

		res := e.Run("grant", "check")
		assert.Equal(t, 1, res.Code, res.Stderr)
		out := strings.Split(strings.TrimSpace(res.Stdout), "\n")
		var held, created string
		for _, l := range out {
			switch {
			case strings.Contains(l, "ws.impl") && strings.Contains(l, "work:ut-1.1:work"):
				held = l
			case strings.Contains(l, "ws.other") && strings.Contains(l, "work:ut-1.2:manage"):
				created = l
			}
		}
		assert.True(t, strings.HasPrefix(held, "ok"), res.Stdout)
		assert.True(t, strings.HasPrefix(created, "WOULD REFUSE"), res.Stdout)
		assert.Contains(t, created, "utena grant new ws.other 'work:ut-1.2:manage'")
		assert.Equal(t, "2 would refuse", strings.Split(out[len(out)-1], ", ")[1], "and ws.other's create under ut-1")

		res = e.Run("grant", "new", "ws.other", "work:ut-1.2:manage")
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("grant", "new", "ws.other", "work:ut-1.*:create")
		require.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("grant", "check")
		assert.Equal(t, 0, res.Code, res.Stdout+res.Stderr)
		assert.NotContains(t, res.Stdout, "WOULD REFUSE")

		res = e.Run("grant", "check", "--json")
		assert.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"grant":"work:ut-1.2:manage"`)
		assert.Contains(t, res.Stdout, `"status":"ok"`)
		assert.Contains(t, res.Stdout, `"would_refuse":0`)
	})
}

func init() {
	add("grant new: work:P.*:manage covers an item in P, and an item of another project stays 20", func(t *testing.T, e *env) {
		handedOver(t, e)
		e.Shim.ReplyFor("show", approvalTask("ut-1.2", "", "utena:approver:ws.impl"), "", 0)

		res := e.Run("grant", "new", "ws.other", "work:ut-1.2:manage")
		require.Equal(t, 0, res.Code, res.Stderr)

		e.Shim.ReplyFor("show", `[{"id":"ut-2.1","title":"T","status":"open","issue_type":"task","parent":"ut-2","labels":["project:beta"]}]`, "", 0)
		res = e.Run("grant", "new", "ws.other", "work:ut-2.1:manage")
		assert.Equal(t, 20, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "needs work:ut-2.1:manage")
	})
}
