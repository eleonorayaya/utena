package e2e

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/work"
)

type nothingHeld struct{}

func (nothingHeld) InProgressAll(context.Context) ([]work.Item, error) { return nil, nil }

func asPerson(e *env) {
	delete(e.extra, "UTENA_WORKSPACE")
	delete(e.extra, "UTENA_AGENT")
}

func asAgent(e *env) {
	e.Env("UTENA_WORKSPACE", "ws")
	e.Env("UTENA_AGENT", "impl")
}

func handedOver(t *testing.T, e *env) string {
	t.Helper()
	who := osActor(t)
	if who == "owner" {
		t.Skip("the OS user's name is not a valid person name")
	}
	e.Project("alpha")
	seedAgent(t, e, "ws", "impl")
	seedAgent(t, e, "ws", "other")
	_, err := grant.NewStore(e.Server.DB).HandOver(context.Background(), who, nothingHeld{})
	require.NoError(t, err)
	return who
}

func newGrant(t *testing.T, e *env, principal, spec string) string {
	t.Helper()
	res := e.Run("grant", "new", principal, spec)
	require.Equal(t, 0, res.Code, res.Stderr)
	id := strings.TrimSpace(res.Stdout)
	require.NotEmpty(t, id)
	return id
}

func init() {
	add("grant: new copies a held grant, ls shows it, and a wider or unheld one is refused with 20", func(t *testing.T, e *env) {
		who := handedOver(t, e)

		g1 := newGrant(t, e, "ws.impl", "work:alpha.*:create")

		res := e.Run("grant", "ls", "--to", "ws.impl")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, g1)
		assert.Contains(t, res.Stdout, "work:alpha.*:create")
		assert.Contains(t, res.Stdout, who)
		assert.Contains(t, res.Stdout, "delegation")
		res = e.Run("grant", "ls", "--to", "ws.impl", "--json")
		require.Equal(t, 0, res.Code, res.Stderr)
		assert.Contains(t, res.Stdout, `"grant":"work:alpha.*:create"`)
		assert.Contains(t, res.Stdout, `"id":"`+g1+`"`)

		asAgent(e)
		newGrant(t, e, "ws.other", "work:alpha.*:create")
		for _, spec := range []string{"work:beta.*:create", "work:all:create"} {
			res = e.Run("grant", "new", "ws.other", spec)
			assert.Equal(t, 20, res.Code, spec)
			assert.Equal(t, "utena: grant new: ws.impl may not grant "+spec+": needs "+spec+"\n", res.Stderr)
			assert.Empty(t, res.Stdout)
		}
		res = e.Run("grant", "ls", "--to", "ws.other", "--json")
		assert.Equal(t, 1, strings.Count(res.Stdout, `"to":"ws.other"`), "only the allowed copy was made")
	})

	add("grant: a named approver's own grant is not copied, but a scope approve grant is", func(t *testing.T, e *env) {
		handedOver(t, e)
		db := e.Server.DB.Gorm()
		by := "person:x"
		require.NoError(t, db.Create(&model.Grant{Principal: "ws.impl", Resource: "work", Scope: "ut-9", Action: "approve", Source: model.GrantEvent, GrantedBy: &by}).Error)
		require.NoError(t, db.Create(&model.Grant{Principal: "ws.impl", Resource: "work", Scope: "ut-9.*", Action: "approve", Source: model.GrantEvent, GrantedBy: &by}).Error)
		asAgent(e)

		res := e.Run("grant", "new", "ws.other", "work:ut-9:approve")

		assert.Equal(t, 20, res.Code)
		assert.Contains(t, res.Stderr, "needs work:ut-9:approve")
		assert.Contains(t, res.Stderr, "named approver")
		res = e.Run("grant", "new", "ws.other", "work:ut-9.*:approve")
		assert.Equal(t, 0, res.Code, res.Stderr)
	})

	add("grant: rm is for the maker only, and takes the copies with it", func(t *testing.T, e *env) {
		handedOver(t, e)
		g1 := newGrant(t, e, "ws.impl", "work:alpha.*:create")
		asAgent(e)
		g2 := newGrant(t, e, "ws.other", "work:alpha.*:create")

		asPerson(e)
		res := e.Run("grant", "rm", g2)
		assert.Equal(t, 20, res.Code)
		assert.Contains(t, res.Stderr, "utena: grant rm: ")
		asAgent(e)
		res = e.Run("grant", "rm", g1)
		assert.Equal(t, 20, res.Code, "the agent holds g1 but did not make it")
		res = e.Run("grant", "rm", g2)
		assert.Equal(t, 0, res.Code, res.Stderr)
		res = e.Run("grant", "ls", "--to", "ws.other")
		assert.Empty(t, res.Stdout)

		newGrant(t, e, "ws.other", "work:alpha.*:create")
		asPerson(e)
		res = e.Run("grant", "rm", g1)
		assert.Equal(t, 0, res.Code, res.Stderr)
		for _, who := range []string{"ws.impl", "ws.other"} {
			res = e.Run("grant", "ls", "--to", who)
			assert.Equal(t, 0, res.Code, res.Stderr)
			assert.Empty(t, res.Stdout, "%s holds nothing once the grant it came from is removed", who)
		}
	})

	add("grant: rm of a hand-over row is refused, and bad operands exit 2 or 3", func(t *testing.T, e *env) {
		who := handedOver(t, e)
		res := e.Run("grant", "ls", "--by", who, "--json")
		require.Equal(t, 0, res.Code, res.Stderr)
		id := firstID(t, res.Stdout)

		res = e.Run("grant", "rm", id)
		assert.Equal(t, 20, res.Code, "an event row is nobody's to remove")
		res = e.Run("grant", "rm", "no-such-grant")
		assert.Equal(t, 3, res.Code)
		res = e.Run("grant", "new", "ws.nobody", "work:alpha.*:create")
		assert.Equal(t, 3, res.Code, res.Stderr)
		res = e.Run("grant", "new", "ws.impl", "bogus:alpha:create")
		assert.Equal(t, 2, res.Code, res.Stderr)
		res = e.Run("grant", "new", "ws.impl", "work:alpha.*:fly")
		assert.Equal(t, 2, res.Code, res.Stderr)
		res = e.Run("grant", "new", "ws.impl", "projects:alpha:create")
		assert.Equal(t, 2, res.Code, res.Stderr)
		res = e.Run("grant", "new", "me", "work:alpha.*")
		assert.Equal(t, 2, res.Code, res.Stderr)
		assert.Empty(t, e.BdCalls())
	})
}

func firstID(t *testing.T, jsonOut string) string {
	t.Helper()
	_, rest, ok := strings.Cut(jsonOut, `"id":"`)
	require.True(t, ok, jsonOut)
	id, _, _ := strings.Cut(rest, `"`)
	return id
}
