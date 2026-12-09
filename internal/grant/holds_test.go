package grant_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestStore_HoldsCoversByScope(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		scope  string
		target grant.Target
		want   bool
	}{
		{"all covers anything", "all", grant.NewTarget("ut-1.2"), true},
		{"exact covers itself", "ut-1.2", grant.NewTarget("ut-1.2"), true},
		{"exact does not cover a child", "ut-1.2", grant.NewTarget("ut-1.2.3"), false},
		{"exact does not cover its parent", "ut-1.2", grant.NewTarget("ut-1"), false},
		{"star covers a child", "ut-1.*", grant.NewTarget("ut-1.2"), true},
		{"star covers a grandchild", "ut-1.*", grant.NewTarget("ut-1.2.3"), true},
		{"star covers by an ancestor in the middle", "ut-1.2.*", grant.NewTarget("ut-1.2.3"), true},
		{"star does not cover its own base", "ut-1.*", grant.NewTarget("ut-1"), false},
		{"star does not cover a sibling", "ut-1.2.*", grant.NewTarget("ut-1.3"), false},
		{"star does not cover another tree", "ut-1.*", grant.NewTarget("ut-10.2"), false},
		{"project star covers an item of the project", "alpha.*", grant.NewTarget("ut-1.2", "alpha"), true},
		{"project star does not cover an item of another project", "alpha.*", grant.NewTarget("ut-1.2", "beta"), false},
		{"project exact covers the project", "alpha", grant.NewTarget("alpha"), true},
		{"project exact does not cover its items", "alpha", grant.NewTarget("ut-1.2", "alpha"), false},
		{"agent workspace star covers an agent in it", "ws-g.*", grant.NewTarget("ws-g.impl"), true},
		{"agent workspace star does not cover another workspace", "ws-g.*", grant.NewTarget("ws-h.impl"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := testsupport.NewMigratedDB(t)
			store := grant.NewStore(db)
			require.NoError(t, db.Gorm().Create(&model.Grant{Principal: "ws.a", Resource: "work", Scope: tt.scope, Action: "create", Source: model.GrantEvent}).Error)

			got, err := store.Holds(context.Background(), "ws.a", "work", "create", tt.target)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStore_HoldsMatchesPrincipalResourceAndAction(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	store := grant.NewStore(db)
	require.NoError(t, db.Gorm().Create(&model.Grant{Principal: "ws.a", Resource: "work", Scope: "all", Action: "create", Source: model.GrantEvent}).Error)

	for _, tc := range []struct{ principal, resource, action string }{
		{"ws.b", "work", "create"},
		{"ws.a", "agents", "create"},
		{"ws.a", "work", "manage"},
	} {
		got, err := store.Holds(context.Background(), tc.principal, tc.resource, tc.action, grant.NewTarget("ut-1"))
		require.NoError(t, err)
		assert.False(t, got, "%v", tc)
	}
}

func TestWanted_CoveredByTheScopesThatCoverTheItem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		held, wanted string
		projects     []string
		want         bool
	}{
		{"all", "all", nil, true},
		{"all", "ut-1", nil, true},
		{"ut-1", "all", nil, false},
		{"ut-1", "ut-1", nil, true},
		{"ut-1", "ut-1.*", nil, false},
		{"ut-1.*", "ut-1.*", nil, true},
		{"ut-1.*", "ut-1.2.*", nil, true},
		{"ut-1.*", "ut-1", nil, false},
		{"ut-1.2.*", "ut-1.*", nil, false},
		{"ut-1.*", "all", nil, false},
		{"alpha.*", "ut-1.2", nil, false},
		{"alpha.*", "ut-1.2", []string{"alpha"}, true},
		{"alpha.*", "ut-1.*", []string{"alpha"}, true},
		{"alpha.*", "ut-1.2", []string{"beta"}, false},
		{"alpha", "ut-1.2", []string{"alpha"}, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, grant.Wanted(tt.wanted, tt.projects...).Covered(tt.held), "%s covers %s in %v", tt.held, tt.wanted, tt.projects)
	}
}
