package grant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type underTest struct {
	grant.Grants
	addProject func(name string)
}

func scopesHeld(t *testing.T, s grant.Grants, who, resource, action string) []string {
	t.Helper()
	out, err := s.StarScopes(context.Background(), who, resource, action)
	require.NoError(t, err)
	return out
}

func holds(t *testing.T, s grant.Grants, who, resource, action string, target grant.Target) bool {
	t.Helper()
	ok, err := s.Holds(context.Background(), who, resource, action, target)
	require.NoError(t, err)
	return ok
}

func runStoreContract(t *testing.T, newStore func(t *testing.T) underTest) {
	root := func(principal, resource, scope, action, source string) model.Grant {
		return model.Grant{Principal: principal, Resource: resource, Scope: scope, Action: action, Source: source}
	}
	ctx := context.Background()
	cases := map[string]func(t *testing.T, u underTest){
		"add root says whether the grant is new": func(t *testing.T, u underTest) {
			g := root("ws.a", "work", "ut-1", "work", model.GrantEvent)
			added, err := u.AddRoot(ctx, g)
			require.NoError(t, err)
			assert.True(t, added)
			added, err = u.AddRoot(ctx, g)
			require.NoError(t, err)
			assert.False(t, added)
			added, err = u.AddRoot(ctx, root("ws.a", "work", "ut-1", "approve", model.GrantEvent))
			require.NoError(t, err)
			assert.True(t, added)
		},
		"holds follows the scopes that cover the target": func(t *testing.T, u underTest) {
			for _, scope := range []string{"ut-1.2", "ut-3.*", "alpha.*"} {
				_, err := u.AddRoot(ctx, root("ws.a", "work", scope, "work", model.GrantEvent))
				require.NoError(t, err)
			}
			assert.True(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-1.2")))
			assert.False(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-1.2.3")))
			assert.True(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-3.4.5")))
			assert.False(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-3")))
			assert.True(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-9", "alpha")))
			assert.False(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-9", "beta")))
		},
		"holds matches principal, resource and action": func(t *testing.T, u underTest) {
			_, err := u.AddRoot(ctx, root("ws.a", "work", "all", "work", model.GrantEvent))
			require.NoError(t, err)
			target := grant.NewTarget("ut-1")
			assert.True(t, holds(t, u, "ws.a", "work", "work", target))
			assert.False(t, holds(t, u, "ws.b", "work", "work", target))
			assert.False(t, holds(t, u, "ws.a", "projects", "work", target))
			assert.False(t, holds(t, u, "ws.a", "work", "approve", target))
		},
		"star scopes lists only the star grants of that principal, resource and action": func(t *testing.T, u underTest) {
			for _, g := range []model.Grant{
				root("ws.a", "work", "ut-1.*", "work", model.GrantEvent),
				root("ws.a", "work", "alpha.*", "work", model.GrantEvent),
				root("ws.a", "work", "ut-2", "work", model.GrantEvent),
				root("ws.a", "work", "ut-3.*", "approve", model.GrantEvent),
				root("ws.b", "work", "ut-4.*", "work", model.GrantEvent),
			} {
				_, err := u.AddRoot(ctx, g)
				require.NoError(t, err)
			}
			assert.ElementsMatch(t, []string{"ut-1.*", "alpha.*"}, scopesHeld(t, u, "ws.a", "work", "work"))
			assert.Empty(t, scopesHeld(t, u, "ws.c", "work", "work"))
		},
		"work created gives the creator management and the approver approval": func(t *testing.T, u underTest) {
			require.NoError(t, u.WorkCreated(ctx, "ws.c", "ut-1", "ws.r"))
			item := grant.NewTarget("ut-1")
			child := grant.NewTarget("ut-1.2")
			assert.True(t, holds(t, u, "ws.c", "work", "manage", item))
			assert.False(t, holds(t, u, "ws.c", "work", "work", item))
			assert.True(t, holds(t, u, "ws.c", "work", "create", child))
			assert.False(t, holds(t, u, "ws.c", "work", "create", item))
			assert.True(t, holds(t, u, "ws.c", "work", "manage", child))
			assert.True(t, holds(t, u, "ws.r", "work", "approve", item))
			assert.True(t, holds(t, u, "ws.r", "work", "approve", child))
			assert.False(t, holds(t, u, "ws.r", "work", "manage", item))
		},
		"work created skips an approver none and the stored owner": func(t *testing.T, u underTest) {
			require.NoError(t, u.WorkCreated(ctx, "owner", "ut-1", "none"))
			require.NoError(t, u.WorkCreated(ctx, "ws.c", "ut-2", ""))
			target := grant.NewTarget("ut-1")
			assert.False(t, holds(t, u, "owner", "work", "manage", target))
			assert.False(t, holds(t, u, "none", "work", "approve", target))
			assert.True(t, holds(t, u, "ws.c", "work", "manage", grant.NewTarget("ut-2")))
			assert.False(t, holds(t, u, "", "work", "approve", grant.NewTarget("ut-2")))
		},
		"work created twice or for a creator who approves is quiet": func(t *testing.T, u underTest) {
			require.NoError(t, u.WorkCreated(ctx, "ws.c", "ut-1", "ws.c"))
			require.NoError(t, u.WorkCreated(ctx, "ws.c", "ut-1", "ws.c"))
			assert.True(t, holds(t, u, "ws.c", "work", "approve", grant.NewTarget("ut-1")))
		},
		"set worker gives the assignee work on an item": func(t *testing.T, u underTest) {
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-1.2", Assignee: "ws.a", Creator: "ws.c"}))
			assert.True(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-1.2")))
			assert.False(t, holds(t, u, "ws.a", "work", "create", grant.NewTarget("ut-1.2.3")))
			assert.False(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-1.2.3")))
		},
		"set worker on a goal gives the lead create and work under it": func(t *testing.T, u underTest) {
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-1", Assignee: "ws.a", Creator: "ws.c", Goal: true}))
			child := grant.NewTarget("ut-1.2")
			assert.True(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-1")))
			assert.True(t, holds(t, u, "ws.a", "work", "create", child))
			assert.True(t, holds(t, u, "ws.a", "work", "work", child))
		},
		"set worker hands the rows to a new assignee": func(t *testing.T, u underTest) {
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-1", Assignee: "ws.a", Creator: "ws.c", Goal: true}))
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-1", Assignee: "ws.b", Creator: "ws.c", Goal: true}))
			child := grant.NewTarget("ut-1.2")
			assert.False(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-1")))
			assert.False(t, holds(t, u, "ws.a", "work", "create", child))
			assert.True(t, holds(t, u, "ws.b", "work", "work", grant.NewTarget("ut-1")))
			assert.True(t, holds(t, u, "ws.b", "work", "create", child))
		},
		"set worker with no assignee clears the rows and keeps the creator's create": func(t *testing.T, u underTest) {
			require.NoError(t, u.WorkCreated(ctx, "ws.c", "ut-1", "none"))
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-1", Assignee: "ws.a", Creator: "ws.c", Goal: true}))
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-1", Creator: "ws.c", Goal: true}))
			child := grant.NewTarget("ut-1.2")
			assert.False(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-1")))
			assert.False(t, holds(t, u, "ws.a", "work", "create", child))
			assert.True(t, holds(t, u, "ws.c", "work", "create", child))
			assert.True(t, holds(t, u, "ws.c", "work", "manage", grant.NewTarget("ut-1")))
		},
		"set worker leaves delegations and other items alone": func(t *testing.T, u underTest) {
			_, err := u.AddRoot(ctx, root("ws.d", "work", "ut-1", "work", model.GrantDelegation))
			require.NoError(t, err)
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-2", Assignee: "ws.a", Creator: "ws.c"}))
			require.NoError(t, u.SetWorker(ctx, grant.Worker{ID: "ut-1", Assignee: "ws.a", Creator: "ws.c"}))
			assert.True(t, holds(t, u, "ws.d", "work", "work", grant.NewTarget("ut-1")))
			assert.True(t, holds(t, u, "ws.a", "work", "work", grant.NewTarget("ut-2")))
		},
		"handed over is empty until a person source exists and then the first by name": func(t *testing.T, u underTest) {
			who, err := u.HandedOver(ctx)
			require.NoError(t, err)
			assert.Empty(t, who)
			_, err = u.AddRoot(ctx, root("ws.a", "work", "all", "work", model.GrantEvent))
			require.NoError(t, err)
			who, err = u.HandedOver(ctx)
			require.NoError(t, err)
			assert.Empty(t, who)
			for _, p := range []string{"person:zed", "person:amy", "person:zed"} {
				_, err = u.AddRoot(ctx, root(p, "projects", "all", "create", model.GrantPerson))
				require.NoError(t, err)
			}
			who, err = u.HandedOver(ctx)
			require.NoError(t, err)
			assert.Equal(t, "person:amy", who)
		},
		"projects are listed by name": func(t *testing.T, u underTest) {
			none, err := u.Projects(ctx)
			require.NoError(t, err)
			assert.Empty(t, none)
			u.addProject("beta")
			u.addProject("alpha")
			names, err := u.Projects(ctx)
			require.NoError(t, err)
			assert.Equal(t, []string{"alpha", "beta"}, names)
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c(t, newStore(t))
		})
	}
}

func TestFakeStore_Contract(t *testing.T) {
	t.Parallel()
	runStoreContract(t, func(*testing.T) underTest {
		f := grant.NewFakeStore()
		return underTest{Grants: f, addProject: f.AddProject}
	})
}

func TestStore_Contract(t *testing.T) {
	t.Parallel()
	runStoreContract(t, func(t *testing.T) underTest {
		db := testsupport.NewMigratedDB(t)
		host := model.Host{Name: "box", Endpoint: "unix:///s"}
		require.NoError(t, db.Gorm().Create(&host).Error)
		return underTest{Grants: grant.NewStore(db), addProject: func(name string) {
			require.NoError(t, db.Gorm().Create(&model.Project{Name: name, HostID: host.ID}).Error)
		}}
	})
}

func TestFakeStore_FailMakesEveryCallReturnTheErrorAndCallsAreRecorded(t *testing.T) {
	t.Parallel()
	f := grant.NewFakeStore()
	boom := errors.New("boom")
	f.Fail(boom)
	ctx := context.Background()

	_, err := f.AddRoot(ctx, model.Grant{})
	assert.ErrorIs(t, err, boom)
	assert.ErrorIs(t, f.WorkCreated(ctx, "a", "ut-1", "b"), boom)
	assert.ErrorIs(t, f.SetWorker(ctx, grant.Worker{}), boom)
	_, err = f.HandedOver(ctx)
	assert.ErrorIs(t, err, boom)
	_, err = f.Projects(ctx)
	assert.ErrorIs(t, err, boom)
	_, err = f.Holds(ctx, "a", "work", "work", grant.NewTarget("ut-1"))
	assert.ErrorIs(t, err, boom)
	_, err = f.StarScopes(ctx, "a", "work", "work")
	assert.ErrorIs(t, err, boom)
	assert.Equal(t, []string{"addroot", "workcreated", "setworker", "handedover", "projects", "holds", "starscopes"}, f.Calls())

	f.Fail(nil)
	require.NoError(t, f.WorkCreated(ctx, "a", "ut-1", "b"))
}
