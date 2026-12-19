package e2e

import (
	"os/user"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var personName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,62}$`)

// osActor is the actor the server derives from the Utena-User header the child sends: the OS user of
// this process, which is also the child's, as person:NAME. A name the server cannot accept is not
// sent, and the caller stays owner.
func osActor(t *testing.T) string {
	t.Helper()
	u, err := user.Current()
	require.NoError(t, err)
	if !personName.MatchString(u.Username) {
		return "owner"
	}
	return "person:" + u.Username
}

const storedOwnerJSON = `[{"id":"ut-1.2","title":"The task","status":"in_progress","issue_type":"task","assignee":"owner","created_by":"owner","labels":["project:alpha"]}]`

func init() {
	add("hand-over: under token auth the CLI acts as the OS user, not as owner", func(t *testing.T, e *env) {
		e.Project("alpha")
		e.Shim.ReplyFor("create", "ut-1\n", "", 0)
		who := osActor(t)

		res := e.Run("work", "new", "-p", "alpha", "Ship it")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, [][]string{e.BdCall(who, "create", "--title=Ship it", "-t", "epic", "-l", "project:alpha,utena:approver:"+who, "--silent", "--id=ut-1")}, e.BdCalls())
	})

	add("hand-over: an agent sends no user and acts as itself, not as the person", func(t *testing.T, e *env) {
		e.Env("UTENA_WORKSPACE", "ws")
		e.Env("UTENA_AGENT", "impl")

		res := e.Run("work", "show", "ut-1.2")

		assert.Equal(t, 3, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "agent impl is not in workspace ws")
		assert.Empty(t, e.BdCalls())
	})

	add("hand-over: before a hand-over the stored owner stays owner", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", storedOwnerJSON, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "show", "ut-1.2", "--json")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"assignee":"owner"`)
		assert.Contains(t, res.Stdout, `"creator":"owner"`)
	})

	add("hand-over: after it the stored owner reads as the person and bd is not rewritten", func(t *testing.T, e *env) {
		e.Server.Work.Client.WithOwnerAlias("person:ann")
		e.Shim.ReplyFor("show", storedOwnerJSON, "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		res := e.Run("work", "show", "ut-1.2", "--json")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"assignee":"person:ann"`)
		assert.Contains(t, res.Stdout, `"creator":"person:ann"`)
		for _, c := range e.BdCalls() {
			assert.NotContains(t, []string{"update", "create", "close"}, c[4], "bd holds what it held")
		}
	})

	add("hand-over: work ls --mine for the person also asks for what owner holds", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Server.Work.Client.WithOwnerAlias(who)
		e.Shim.ReplyFor("list", storedOwnerJSON, "", 0)

		res := e.Run("work", "ls", "--mine")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, "ut-1.2")
		var assignees []string
		for _, c := range e.BdCalls() {
			for i, a := range c {
				if a == "--assignee" {
					assignees = append(assignees, c[i+1])
				}
			}
		}
		assert.Equal(t, []string{who, "owner"}, assignees)
	})
}
