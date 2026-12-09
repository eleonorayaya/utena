package grant_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestChecker_RequireByMode(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	store := grant.NewStore(db)
	require.NoError(t, db.Gorm().Create(&model.Grant{Principal: "ws.a", Resource: "work", Scope: "alpha.*", Action: "work", Source: model.GrantEvent}).Error)
	ctx := context.Background()
	have := grant.WorkNeed("work", "ut-1.2", "alpha")
	lack := grant.WorkNeed("approve", "ut-1.2", "alpha")

	t.Run("a held need passes in both modes and logs nothing", func(t *testing.T) {
		for _, mode := range []grant.Mode{grant.ModeLog, grant.ModeEnforce} {
			var buf bytes.Buffer
			c := grant.NewChecker(store, mode, slog.New(slog.NewTextHandler(&buf, nil)))
			require.NoError(t, c.Require(ctx, "ws.a", "done", "work", "ut-1.2", have))
			assert.Empty(t, buf.String())
		}
	})
	t.Run("log names the missing need and lets the request go on", func(t *testing.T) {
		var buf bytes.Buffer
		c := grant.NewChecker(store, grant.ModeLog, slog.New(slog.NewTextHandler(&buf, nil)))
		require.NoError(t, c.Require(ctx, "ws.a", "approve", "work", "ut-1.2", have, lack))
		assert.Contains(t, buf.String(), "permission would be refused")
		assert.Contains(t, buf.String(), "needs=work:ut-1.2:approve")
		assert.Contains(t, buf.String(), "who=ws.a")
	})
	t.Run("enforce refuses with 403 naming the first missing need", func(t *testing.T) {
		c := grant.NewChecker(store, grant.ModeEnforce, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
		err := c.Require(ctx, "ws.a", "approve", "work", "ut-1.2", have, lack)
		var app *apperror.Error
		require.ErrorAs(t, err, &app)
		assert.Equal(t, apperror.Forbidden, app.Category)
		assert.Equal(t, "ws.a may not approve work ut-1.2: needs work:ut-1.2:approve", app.Message)
	})
}
