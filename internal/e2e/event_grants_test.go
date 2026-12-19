package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

func grantRows(t *testing.T, e *env) []string {
	t.Helper()
	var list []model.Grant
	require.NoError(t, e.Server.DB.Gorm().Find(&list).Error)
	out := []string{}
	for _, g := range list {
		by := "-"
		if g.GrantedBy != nil {
			by = *g.GrantedBy
		}
		out = append(out, fmt.Sprintf("%s %s:%s:%s %s by %s", g.Principal, g.Resource, g.Scope, g.Action, g.Source, by))
	}
	slices.Sort(out)
	return out
}

func eventRows(principal, resource, scope, by string, actions ...string) []string {
	var out []string
	for _, a := range actions {
		out = append(out, fmt.Sprintf("%s %s:%s:%s event by %s", principal, resource, scope, a, by))
	}
	return out
}

func sorted(lists ...[]string) []string {
	out := slices.Concat(lists...)
	slices.Sort(out)
	return out
}

func init() {
	add("event grants: each thing that happens writes exactly its rows, and none twice", func(t *testing.T, e *env) {
		who := osActor(t)
		if who == "owner" {
			t.Skip("the OS user name is not a person name the server accepts")
		}
		seedAgent(t, e, "ws", "impl")
		doc := filepath.Join(e.tmp, "plan.md")
		require.NoError(t, os.WriteFile(doc, []byte("# Plan\n"), 0o600))
		open := `[{"id":"ut-1.1","title":"T","status":"open","issue_type":"task","parent":"ut-1","labels":["project:alpha"]}]`
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)
		e.Shim.ReplyFor("show", open, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)
		e.Shim.ReplyFor("update", "", "", 0)
		e.Shim.ReplyFor("unclaim", "", "", 0)

		assert.Empty(t, grantRows(t, e))

		project := sorted(
			eventRows(who, "projects", "alpha", who, "manage", "delete"),
			eventRows(who, "work", "alpha", who, "manage"),
			eventRows(who, "work", "alpha.*", who, "create", "manage", "work", "approve"),
		)
		require.Equal(t, 0, e.Run("project", "new", "alpha").Code)
		assert.Equal(t, project, grantRows(t, e), "project new")

		res := e.Run("work", "new", "G", "-p", "alpha", "--approver", "ws.impl")
		require.Equal(t, 0, res.Code, res.Stderr)
		created := sorted(project,
			eventRows(who, "work", "ut-1", who, "manage"),
			eventRows(who, "work", "ut-1.*", who, "create", "manage"),
			eventRows("ws.impl", "work", "ut-1", who, "approve"),
			eventRows("ws.impl", "work", "ut-1.*", who, "approve"),
		)
		assert.Equal(t, created, grantRows(t, e), "work new")

		for range 2 {
			res = e.Run("work", "assign", "ut-1.1", "ws.impl")
			require.Equal(t, 0, res.Code, res.Stderr)
			assigned := sorted(created, eventRows("ws.impl", "work", "ut-1.1", "-", "work"))
			assert.Equal(t, assigned, grantRows(t, e), "work assign, run again")
		}
		assigned := sorted(created, eventRows("ws.impl", "work", "ut-1.1", "-", "work"))

		res = e.Run("artifact", "new", "ut-1.1", doc)
		require.Equal(t, 0, res.Code, res.Stderr)
		attached := sorted(assigned, eventRows(who, "artifacts", "ut-1.1/plan.md@1", who, "delete"))
		assert.Equal(t, attached, grantRows(t, e), "artifact new")

		e.Shim.ReplyFor("show", `[{"id":"ut-1.1","title":"T","status":"in_progress","issue_type":"task","assignee":"ws.impl","parent":"ut-1","labels":["project:alpha"]}]`, "", 0)
		res = e.Run("work", "unassign", "ut-1.1")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, sorted(created, eventRows(who, "artifacts", "ut-1.1/plan.md@1", who, "delete")), grantRows(t, e), "work unassign")
	})
}
