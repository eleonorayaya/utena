package e2e

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/model"
)

// holdWork gives principal the work grant on item id, as a delegation, so that a check finds it
// without reading the item.
func holdWork(t *testing.T, e *env, principal, id string, actions ...string) {
	t.Helper()
	if len(actions) == 0 {
		actions = []string{"work"}
	}
	for _, a := range actions {
		require.NoError(t, e.Server.DB.Gorm().Create(&model.Grant{Principal: principal, Resource: "work", Scope: id, Action: a, Source: model.GrantEvent}).Error)
	}
}
