package grant_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
)

func seeded(t *testing.T, scopes ...string) *grant.FakeStore {
	t.Helper()
	f := grant.NewFakeStore()
	for _, scope := range scopes {
		_, err := f.AddRoot(context.Background(), model.Grant{Principal: "ws.a", Resource: "work", Scope: scope, Action: "work", Source: model.GrantEvent})
		require.NoError(t, err)
	}
	return f
}

func TestChecker_RequireByMode(t *testing.T) {
	t.Parallel()
	store := seeded(t, "alpha.*")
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

func TestChecker_RequireWhenTheLookupFails(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	need := grant.WorkNeed("work", "ut-1")
	ctx := context.Background()

	t.Run("enforce returns the error", func(t *testing.T) {
		store := seeded(t)
		store.Fail(boom)
		c := grant.NewChecker(store, grant.ModeEnforce, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
		assert.ErrorIs(t, c.Require(ctx, "ws.a", "done", "work", "ut-1", need), boom)
	})
	t.Run("log reports it and lets the request go on", func(t *testing.T) {
		store := seeded(t)
		store.Fail(boom)
		var buf bytes.Buffer
		c := grant.NewChecker(store, grant.ModeLog, slog.New(slog.NewTextHandler(&buf, nil)))
		require.NoError(t, c.Require(ctx, "ws.a", "done", "work", "ut-1", need))
		assert.Contains(t, buf.String(), "permission check failed")
	})
}

func TestChecker_MissingIsTheFirstNeedNotHeld(t *testing.T) {
	t.Parallel()
	c := grant.NewChecker(seeded(t, "ut-1"), grant.ModeEnforce, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	ctx := context.Background()
	held := grant.WorkNeed("work", "ut-1")
	lackA := grant.WorkNeed("work", "ut-2")
	lackB := grant.WorkNeed("work", "ut-3")

	missing, err := c.Missing(ctx, "ws.a", held)
	require.NoError(t, err)
	assert.Nil(t, missing)
	missing, err = c.Missing(ctx, "ws.a", held, lackA, lackB)
	require.NoError(t, err)
	require.NotNil(t, missing)
	assert.Equal(t, "work:ut-2:work", missing.String())
}

func TestChecker_NeedsProjectOnlyForAStarThatIsNotAnAncestor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	need := grant.WorkNeed("work", "ut-1.2")
	tests := []struct {
		name   string
		scopes []string
		want   bool
	}{
		{"no grants", nil, false},
		{"an exact grant", []string{"ut-1.2"}, false},
		{"the item's ancestor star", []string{"ut-1.*"}, false},
		{"another tree's star may be a project", []string{"alpha.*"}, true},
		{"an ancestor star and a project star", []string{"ut-1.*", "alpha.*"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := grant.NewChecker(seeded(t, tt.scopes...), grant.ModeEnforce, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
			got, err := c.NeedsProject(ctx, "ws.a", need)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestChecker_RefuseByMode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var buf bytes.Buffer
	log := grant.NewChecker(seeded(t), grant.ModeLog, slog.New(slog.NewTextHandler(&buf, nil)))
	require.NoError(t, log.Refuse(ctx, "ws.a", "take", "work", "ut-1", "use work assign"))
	assert.Contains(t, buf.String(), "permission would be refused")

	enforce := grant.NewChecker(seeded(t), grant.ModeEnforce, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	err := enforce.Refuse(ctx, "ws.a", "take", "work", "ut-1", "use work assign")
	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, "ws.a may not take work ut-1: use work assign", app.Message)
	assert.Equal(t, grant.ModeEnforce, enforce.Mode())
}
