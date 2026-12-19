package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

// openStatuses is the status filter of the full list of the items that are not closed.
const openStatuses = "open,in_progress,blocked,deferred,pinned,hooked"

// leadRows are the rows the lead of ut-1 holds from its assignment, as heldOn shows them.
var leadRows = []string{"work:ut-1.*:create event", "work:ut-1.*:work event", "work:ut-1:work event"}

// heldOn lists the grants principal holds on ut-1 and under it, as "GRANT FROM", read with grant ls.
func heldOn(t *testing.T, e *env, principal string) []string {
	t.Helper()
	res := e.Run("grant", "ls", "--to", principal, "--json")
	require.Equal(t, 0, res.Code, res.Stderr)
	var list struct{ Grants []api.Grant }
	require.NoError(t, json.Unmarshal([]byte(res.Stdout), &list), res.Stdout)
	out := []string{}
	for _, g := range list.Grants {
		if strings.HasPrefix(g.Grant, "work:ut-1:") || strings.HasPrefix(g.Grant, "work:ut-1.*:") {
			out = append(out, g.Grant+" "+g.From)
		}
	}
	slices.Sort(out)
	return out
}

// goalWorld is the person, handed over, with goal ut-1 in alpha that it created (approver itself), and
// the agents a to f in workspace ws.
func goalWorld(t *testing.T, e *env) string {
	t.Helper()
	who := handedOver(t, e)
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		seedAgent(t, e, "ws", name)
	}
	e.Shim.ReplyFor("create", "ut-1\n", "", 0)
	res := e.Run("work", "new", "G", "-p", "alpha")
	require.Equal(t, 0, res.Code, res.Stderr)
	for _, v := range []string{"update", "close", "label", "note", "unclaim", "claim"} {
		e.Shim.ReplyFor(v, "", "", 0)
	}
	e.Shim.ReplyFor("children", "[]", "", 0)
	e.Shim.ReplyFor("list", "[]", "", 0)
	e.Shim.ReplyFor("show", leadGoalJSON("", who), "", 0)
	return who
}

// leadBy has the person give ut-1 to holder (WS.NAME, or WS alone for the workspace with no lead, which
// only the older -w WS names), and makes bd show it held by holder after.
func leadBy(t *testing.T, e *env, who, holder string) {
	t.Helper()
	asPerson(e)
	args := []string{"work", "assign", "ut-1", holder}
	if !strings.Contains(holder, ".") {
		args = []string{"work", "assign", "ut-1", "-w", holder}
	}
	res := e.Run(args...)
	require.Equal(t, 0, res.Code, res.Stderr)
	if strings.Contains(holder, ".") {
		ledBy(e, who, holder)
	}
}

// ledBy makes bd show ut-1 held by holder, in a show and in the full list of open items.
func ledBy(e *env, who, holder string) {
	e.Shim.ReplyFor("show", leadGoalJSON(holder, who), "", 0)
	e.Shim.ReplyWhen([]string{"list", "--status", openStatuses}, leadGoalJSON(holder, who), "", 0)
}

// goalGiven says whether ut-1 is given to workspace ws on the server.
func goalGiven(t *testing.T, e *env) bool {
	t.Helper()
	var n int64
	require.NoError(t, e.Server.DB.Gorm().Raw("SELECT count(*) FROM assignments a JOIN workspaces w ON w.id = a.workspace_id WHERE a.goal = ? AND w.name = ?", "ut-1", "ws").Scan(&n).Error)
	return n == 1
}

// clearedHolder says whether bd was told to clear the holder of ut-1.
func clearedHolder(e *env) bool {
	for _, c := range e.BdCalls() {
		if slices.Equal(c[4:], []string{"update", "ut-1", "--assignee", ""}) {
			return true
		}
	}
	return false
}

// handOverCLI runs server hand-over as the owner does on the server's host, against the case's database,
// with bd serving items (a list of items, as bd prints them) to it.
func handOverCLI(t *testing.T, e *env, who, items string) Result {
	t.Helper()
	side := bd.NewFakeServe(t, func(r bd.Seen) bd.Reply {
		if r.Path == "/issues" {
			return bd.Reply{Status: 200, Body: `{"items":` + items + `}`}
		}
		return bd.Reply{Status: 200, Body: `{"items":[]}`}
	})
	setting := testsupport.SettingFor(t, e.Server.DatabaseURL)
	vars := map[string]string{setting.Env: setting.Value, "UTENA_WORK_DIR": side.Work.Dir, "UTENA_WORK_SERVE_ADDR": side.Work.ServeAddr}
	return e.RunServer(vars, "server", "hand-over", who)
}

// rmRex answers the rex calls agent rm and workspace rm make for workspace ws and w2, with no panes.
const rmRex = `#!/bin/sh
printf '%s\n' "$*" >> "$(dirname "$0")/rex.log"
case " $* " in
*" block ls "*) echo '{"blocks":[]}' ;;
*" block call "*) echo '{"records":[]}' ;;
*" ls --json "*) echo '{"sessions":[{"session_id":"session:s1","label":"ws"},{"session_id":"session:s2","label":"w2"}]}' ;;
*" new "*) echo '{"session_id":"session:step"}' ;;
*" kill "*|*" run "*) ;;
*) exit 97 ;;
esac
`

func withRmRex(t *testing.T, e *env) {
	t.Helper()
	dir := filepath.Join(e.tmp, "rmrex")
	require.NoError(t, os.Mkdir(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rex"), []byte(rmRex), 0o755))
	e.rexDir = dir
}

func init() {
	add("lead grants: assigning a goal gives its lead work on it and create and work under it, and grant check says ok", func(t *testing.T, e *env) {
		who := goalWorld(t, e)

		leadBy(t, e, who, "ws.a")

		assert.Equal(t, leadRows, heldOn(t, e, "ws.a"))
		res := e.Run("grant", "ls", "--to", "ws.a", "--json")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, 3, strings.Count(res.Stdout, `"to":"ws.a"`), "nothing else: %s", res.Stdout)
		e.Shim.ReplyFor("list", leadGoalJSON("ws.a", who), "", 0)
		res = e.Run("grant", "check")
		assert.Equal(t, 0, res.Code, res.Stdout+res.Stderr)
		for _, g := range []string{"work:ut-1:work", "work:ut-1.*:create", "work:ut-1.*:work"} {
			assert.True(t, strings.HasPrefix(checkLine(res.Stdout, "ws.a", g), "ok"), "%s: %s", g, res.Stdout)
		}
		assert.NotContains(t, res.Stdout, "WOULD REFUSE")
	})

	addEnforce("lead grants: under enforce the lead creates and notes under its goal, and may not edit the goal", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		leadBy(t, e, who, "ws.a")

		asAgentNamed(e, "a")
		e.Shim.ReplyFor("create", "ut-1.1\n", "", 0)
		res := e.Run("work", "new", "T", "--parent", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)

		asPerson(e)
		e.Shim.ReplyFor("show", `[{"id":"ut-1.1","title":"T","status":"open","issue_type":"task","parent":"ut-1","created_by":"ws.a","labels":["utena:approver:ws.a"]}]`, "", 0)
		res = e.Run("work", "assign", "ut-1.1", "ws.d")
		require.Equal(t, 0, res.Code, res.Stderr)

		asAgentNamed(e, "a")
		e.Shim.ReplyFor("show", approvalTask("ut-1.1", "ws.d", "utena:approver:ws.a"), "", 0)
		res = e.Run("work", "note", "ut-1.1", "the brief")
		require.Equal(t, 0, res.Code, res.Stderr)

		e.Shim.ReplyFor("show", leadGoalJSON("ws.a", who), "", 0)
		expectRefusal(t, e, true, "ws.a", "edit", "work:ut-1:manage", "work", "edit", "ut-1", "--title", "x")
	})

	add("lead grants: a new lead takes the rows, the old one loses them, and the creator keeps create under the goal", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		leadBy(t, e, who, "ws.a")

		leadBy(t, e, who, "ws.b")

		assert.Empty(t, heldOn(t, e, "ws.a"))
		assert.Equal(t, leadRows, heldOn(t, e, "ws.b"))
		assert.Contains(t, heldOn(t, e, who), "work:ut-1.*:create event")
		before := grantRows(t, e)
		leadBy(t, e, who, "ws.b")
		assert.Equal(t, before, grantRows(t, e), "assigning B again adds no row")
	})

	add("lead grants: release by the lead and unassign by the person take the rows and keep the creator's create", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		leadBy(t, e, who, "ws.b")

		asAgentNamed(e, "b")
		res := e.Run("work", "release", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Empty(t, heldOn(t, e, "ws.b"))
		assert.Contains(t, heldOn(t, e, who), "work:ut-1.*:create event")

		leadBy(t, e, who, "ws.c")
		require.Equal(t, leadRows, heldOn(t, e, "ws.c"))
		res = e.Run("work", "unassign", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Empty(t, heldOn(t, e, "ws.c"))
		assert.Contains(t, heldOn(t, e, who), "work:ut-1.*:create event")
	})

	add("lead grants: agent rm of the lead takes its rows and its hold, and the goal stays given to the workspace", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		withRmRex(t, e)
		leadBy(t, e, who, "ws.e")
		require.Equal(t, leadRows, heldOn(t, e, "ws.e"))

		res := e.Run("agent", "rm", "ws.e")
		require.Equal(t, 0, res.Code, res.Stderr)

		assert.Empty(t, heldOn(t, e, "ws.e"))
		assert.Contains(t, heldOn(t, e, who), "work:ut-1.*:create event")
		assert.True(t, clearedHolder(e), "bd clears the holder of ut-1: %v", e.BdCalls())
		assert.True(t, goalGiven(t, e), "ut-1 is still given to ws")
		ledBy(e, who, "")
		leadBy(t, e, who, "ws.f")
		assert.Equal(t, leadRows, heldOn(t, e, "ws.f"))
	})

	add("lead grants: workspace rm while an agent of it leads takes the lead's rows and keeps the creator's create", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		withRmRex(t, e)
		seedAgent(t, e, "w2", "c")
		asPerson(e)
		res := e.Run("work", "assign", "ut-1", "w2.c")
		require.Equal(t, 0, res.Code, res.Stderr)
		e.Shim.ReplyFor("show", leadGoalJSON("w2.c", who), "", 0)
		require.Equal(t, leadRows, heldOn(t, e, "w2.c"))

		res = e.Run("workspace", "rm", "w2")
		require.Equal(t, 0, res.Code, res.Stderr)

		assert.Empty(t, heldOn(t, e, "w2.c"))
		assert.Contains(t, heldOn(t, e, who), "work:ut-1.*:create event")
		assert.True(t, clearedHolder(e), "bd clears the holder of ut-1: %v", e.BdCalls())
	})

	// work assign G me is refused today ("it is a goal, not a task"), so a person leads a goal only as bd
	// holds it (the stored owner, read as the person): the hand-over writes the person's lead rows.
	add("lead grants: the person as lead gets work under the goal, and release keeps the create it made", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		leadBy(t, e, who, "ws")

		res := handOverCLI(t, e, who, leadGoalJSON(who, who))
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, heldOn(t, e, who), "work:ut-1.*:work event")

		ledBy(e, who, who)
		res = e.Run("work", "release", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)
		held := heldOn(t, e, who)
		assert.NotContains(t, held, "work:ut-1.*:work event")
		assert.NotContains(t, held, "work:ut-1:work event")
		assert.Contains(t, held, "work:ut-1.*:create event")
	})

	add("lead grants: a grant the person delegated to the lead survives its release", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		newGrant(t, e, "ws.a", "work:ut-1.*:work")
		leadBy(t, e, who, "ws.a")

		asAgentNamed(e, "a")
		res := e.Run("work", "release", "ut-1")
		require.Equal(t, 0, res.Code, res.Stderr)

		asPerson(e)
		assert.Equal(t, []string{"work:ut-1.*:work delegation"}, heldOn(t, e, "ws.a"))
	})

	addEnforce("lead grants: moving the goal to another project keeps its lead's rows, and the lead still creates under it", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		e.Project("beta")
		leadBy(t, e, who, "ws.a")

		res := e.Run("work", "move", "ut-1", "-p", "beta")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, leadRows, heldOn(t, e, "ws.a"))

		e.Shim.ReplyFor("show", strings.ReplaceAll(leadGoalJSON("ws.a", who), "project:alpha", "project:beta"), "", 0)
		asAgentNamed(e, "a")
		e.Shim.ReplyFor("create", "ut-1.1\n", "", 0)
		res = e.Run("work", "new", "T", "--parent", "ut-1")
		assert.Equal(t, 0, res.Code, res.Stderr)
	})

	add("lead grants: a goal given to a workspace with no agent writes no row and has no lead line", func(t *testing.T, e *env) {
		who := goalWorld(t, e)
		before := grantRows(t, e)

		leadBy(t, e, who, "ws")

		assert.Equal(t, before, grantRows(t, e))
		res := e.Run("grant", "check")
		assert.Equal(t, 0, res.Code, res.Stdout+res.Stderr)
		assert.NotContains(t, res.Stdout, "lead of ut-1")
	})

	add("lead grants: a second hand-over writes the rows of today's leads and holders once, and grant check reaches 0", func(t *testing.T, e *env) {
		seedAgent(t, e, "ws", "a")
		seedAgent(t, e, "ws", "d")
		who := handedOver(t, e)
		items := joinItems(
			leadGoalJSON("ws.a", who),
			`[{"id":"ut-1.1","title":"T","status":"in_progress","issue_type":"task","parent":"ut-1","assignee":"ws.d","created_by":"`+who+`","labels":["project:alpha"]}]`,
			`[{"id":"ut-2","title":"H","status":"open","issue_type":"epic","created_by":"`+who+`","labels":["project:alpha"]}]`,
		)
		e.Shim.ReplyFor("list", items, "", 0)
		assert.Empty(t, heldOn(t, e, "ws.a"))

		res := handOverCLI(t, e, who, items)
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "handed over to "+who+": 4 added, ")

		assert.Equal(t, leadRows, heldOn(t, e, "ws.a"))
		res = e.Run("grant", "ls", "--to", "ws.d", "--json")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"grant":"work:ut-1.1:work"`)
		var unassigned int64
		require.NoError(t, e.Server.DB.Gorm().Model(&model.Grant{}).Where("scope IN ?", []string{"ut-2", "ut-2.*"}).Count(&unassigned).Error)
		assert.Zero(t, unassigned, "no row for the goal with no assignee")
		res = e.Run("grant", "check")
		assert.Equal(t, 0, res.Code, res.Stdout+res.Stderr)

		res = handOverCLI(t, e, who, items)
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, ": 0 added, ")
	})
}
