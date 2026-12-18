package assignment_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
)

func TestWhoami_APersonIsPersonAndTheirName(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)

	out, err := w.c.AsUser("ann").Whoami(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "person:ann", out.Principal)
}

func TestWhoami_TheOwnerAliasNamesTheLegacyOwner(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	w.work.Client.WithOwnerAlias("person:ann")

	out, err := w.c.Whoami(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "person:ann", out.Principal)
}

func TestWhoami_AnAgentIsWorkspaceDotName(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)
	w.agent("ws-a", "impl")

	out, err := w.c.As("ws-a", "impl", "").Whoami(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "ws-a.impl", out.Principal)
}

func TestWhoami_ACallerWithNoNameIsTheOwner(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)

	out, err := w.c.Whoami(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "owner", out.Principal)
}

func TestWhoami_AnUnknownAgentIsNotFound(t *testing.T) {
	t.Parallel()
	w := newFakeWorld(t)

	_, err := w.c.As("ws-a", "ghost", "").Whoami(context.Background())

	assert.Equal(t, apperror.NotFound, category(t, err))
}
