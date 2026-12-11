package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

const unheldTaskJSON = `[{"id":"ut-1.2","title":"The task","status":"open","issue_type":"task","labels":["project:alpha"]}]`

func heldTaskJSON(assignee string) string {
	return `[{"id":"ut-1.2","title":"The task","status":"in_progress","issue_type":"task","assignee":"` + assignee + `","created_by":"owner","labels":["project:alpha"]}]`
}

// know makes name a person the server has seen sign in, under the login subject when there is one.
func know(t *testing.T, e *env, name, subject string) {
	t.Helper()
	require.NoError(t, e.Server.DB.Gorm().Create(&model.Person{Name: name, Subject: subject, FirstSeen: time.Now(), LastSeen: time.Now()}).Error)
}

// callsOf are the bd calls whose command is verb, each as its actor and the arguments after the command.
func callsOf(e *env, verb string) [][]string {
	var out [][]string
	for _, c := range e.BdCalls() {
		if len(c) > 4 && c[4] == verb {
			out = append(out, append([]string{c[1]}, c[5:]...))
		}
	}
	return out
}

func init() {
	// Log: the unknown person refusal.
	addLog("people: assign refuses a person the server does not know, with no bd call", func(t *testing.T, e *env) {
		for _, args := range [][]string{
			{"work", "assign", "ut-1.2", "person:nobody"},
			{"work", "assign", "ut-1.2", "--to", "nobody"},
		} {
			res := e.Run(args...)

			assert.Equal(t, 1, res.Code, "%v: %s", args, res.Stderr)
			assert.Contains(t, res.Stderr, "nobody is not a person this server knows: they sign in once first")
		}
		assert.Empty(t, e.BdCalls())
	})

	// Log: the agent-as-person refusal.
	addLog("people: assign refuses an agent as a person and still gives it work by its own name", func(t *testing.T, e *env) {
		seedAgent(t, e, "ws", "impl")
		for _, args := range [][]string{
			{"work", "assign", "ut-1.2", "--to", "ws.impl"},
			{"work", "assign", "ut-1.2", "person:ws.impl"},
		} {
			res := e.Run(args...)

			assert.Equal(t, 2, res.Code, "%v: %s", args, res.Stderr)
			assert.Contains(t, res.Stderr, "that is an agent: use work assign ID ws.impl")
		}
		assert.Empty(t, e.BdCalls())

		e.Shim.ReplyFor("show", unheldTaskJSON, "", 0)
		res := e.Run("work", "assign", "ut-1.2", "ws.impl")

		assert.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, [][]string{{"ws.impl", "ut-1.2", "--claim"}}, callsOf(e, "update"))
	})

	// Log: the claim as the person; assign to a known person under enforce runs in daily_flows_test.go.
	addLog("people: assign to a known person claims the task as them", func(t *testing.T, e *env) {
		know(t, e, "ann", "")
		e.Shim.ReplyFor("show", unheldTaskJSON, "", 0)

		res := e.Run("work", "assign", "ut-1.2", "person:ann")

		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Equal(t, [][]string{{"person:ann", "ut-1.2", "--claim"}}, callsOf(e, "update"))
	})

	add("people: a stored uuid reads as the person's name when the server knows it", func(t *testing.T, e *env) {
		const uuid = "3f2504e0-4f89-41d3-9a0c-0305e82c3301"
		e.Shim.ReplyFor("show", heldTaskJSON("person:"+uuid), "", 0)
		e.Shim.ReplyFor("children", "[]", "", 0)

		before := e.Run("work", "show", "ut-1.2", "--json")
		know(t, e, "ann", uuid)
		after := e.Run("work", "show", "ut-1.2", "--json")

		require.Equal(t, 0, before.Code, before.Stderr)
		require.Equal(t, 0, after.Code, after.Stderr)
		assert.Contains(t, before.Stdout, `"assignee":"person:`+uuid+`"`, "no name is known yet: the stored value")
		assert.Contains(t, after.Stdout, `"assignee":"person:ann"`)
		assert.NotContains(t, after.Stdout, uuid)
	})

	// Log: the unassign writes; its manage need is in manage_checks_test.go.
	addLog("people: unassign clears a wrong holder as the stored holder, notes why and closes nothing", func(t *testing.T, e *env) {
		who := osActor(t)
		e.Shim.ReplyFor("show", strings.Replace(heldTaskJSON("person:ann"), `"labels":[`, `"labels":["stuck",`, 1), "", 0)

		res := e.Run("work", "unassign", "ut-1.2", "--reason", "wrong person")

		require.Equal(t, 0, res.Code, res.Stderr)
		// bd's unclaim is what puts the status back to open; the item is released, not edited.
		assert.Equal(t, [][]string{{"person:ann", "ut-1.2"}}, callsOf(e, "unclaim"))
		assert.Empty(t, callsOf(e, "update"), "the status is bd's own unclaim, not a separate update")
		assert.Equal(t, [][]string{{"owner", "remove", "ut-1.2", "stuck"}}, callsOf(e, "label"), "the stuck tag is cleared")
		notes := callsOf(e, "note")
		require.Len(t, notes, 1)
		assert.Contains(t, strings.Join(notes[0], " "), "Unassigned from person:ann by "+who+": wrong person")
		assert.Empty(t, callsOf(e, "close"))
	})

	// Log: nothing held is exit 1.
	addLog("people: unassign of an item nobody holds exits 1", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", unheldTaskJSON, "", 0)

		res := e.Run("work", "unassign", "ut-1.2")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "ut-1.2 is not held by anyone")
		assert.Empty(t, callsOf(e, "unclaim"))
	})

	// Log: the agent-cannot-unassign rule.
	addLog("people: an agent cannot unassign", func(t *testing.T, e *env) {
		asImpl(t, e)
		e.Shim.ReplyFor("show", heldTaskJSON("person:ann"), "", 0)

		res := e.Run("work", "unassign", "ut-1.2")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "an agent cannot unassign; use work release for your own task")
		assert.Empty(t, callsOf(e, "unclaim"))
	})

	// Log: the not-holder release refusal.
	addLog("people: release by someone who is not the holder names the holder and unclaims nothing", func(t *testing.T, e *env) {
		e.Shim.ReplyFor("show", heldTaskJSON("person:ann"), "", 0)

		res := e.Run("work", "release", "ut-1.2")

		assert.Equal(t, 1, res.Code, res.Stderr)
		assert.Contains(t, res.Stderr, "ut-1.2 is held by person:ann, not "+osActor(t))
		assert.Contains(t, res.Stderr, "work unassign ut-1.2")
		assert.Empty(t, callsOf(e, "unclaim"))
	})
}
