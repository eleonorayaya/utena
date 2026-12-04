package roster_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
)

func tagWorld(t *testing.T) (context.Context, *api.Client, func() int64) {
	t.Helper()
	utena, c := newClient(t)
	addHost(t, c, "box", "unix:///s/box")
	_, err := c.AddWorkspace(context.Background(), "demo", "box")
	require.NoError(t, err)
	count := func() int64 {
		var n int64
		require.NoError(t, utena.DB.Gorm().Raw("SELECT count(*) FROM agent_tags").Scan(&n).Error)
		return n
	}
	return context.Background(), c, count
}

func TestAgentTags_AreWrittenWithTheAgentAndReturnedSorted(t *testing.T) {
	t.Parallel()
	ctx, c, count := tagWorld(t)

	created, err := c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "impl", Kind: "claude", Tags: []string{"role:z", "slow", "role:a", "slow"}})
	require.NoError(t, err)
	_, err = c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "plain", Kind: "claude"})
	require.NoError(t, err)
	agents, err := c.ListAgents(ctx, "demo")
	require.NoError(t, err)

	assert.Equal(t, []string{"role:a", "role:z", "slow"}, created.Tags)
	require.Len(t, agents, 2)
	assert.Equal(t, "impl", agents[0].Name)
	assert.Equal(t, []string{"role:a", "role:z", "slow"}, agents[0].Tags)
	assert.Empty(t, agents[1].Tags)
	assert.EqualValues(t, 3, count())
}

func TestAgentTags_ABadTagIsRefusedAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	ctx, c, count := tagWorld(t)

	for _, tag := range []string{"project:x", "has space", "", "-lead", "a,b"} {
		_, err := c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "impl", Kind: "claude", Tags: []string{"fine", tag}})

		require.Error(t, err, tag)
		assert.Equal(t, apperror.Invalid, category(t, err), tag)
	}
	agents, err := c.ListAgents(ctx, "demo")
	require.NoError(t, err)
	assert.Empty(t, agents)
	assert.EqualValues(t, 0, count())
}

func TestAgentTags_ADuplicateAgentWritesNoTags(t *testing.T) {
	t.Parallel()
	ctx, c, count := tagWorld(t)
	_, err := c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "impl", Kind: "claude", Tags: []string{"a"}})
	require.NoError(t, err)

	_, err = c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "impl", Kind: "claude", Tags: []string{"b"}})

	require.Error(t, err)
	assert.Equal(t, apperror.Conflict, category(t, err))
	assert.EqualValues(t, 1, count())
}

func TestAgentTags_RemovingTheAgentRemovesItsTags(t *testing.T) {
	t.Parallel()
	ctx, c, count := tagWorld(t)
	_, err := c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "impl", Kind: "claude", Tags: []string{"a", "b"}})
	require.NoError(t, err)

	require.NoError(t, c.RemoveAgent(ctx, "demo", "impl"))

	assert.EqualValues(t, 0, count())
}

func TestValidateTag_IsTheOneRuleOfTheServiceAndTheClient(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"a", "role:impl", "A1._-x", "x:y"} {
		assert.NoError(t, api.ValidateTag(ok), ok)
	}
	for _, bad := range []string{"", "-a", "project:a", "a b", "a,b", "a/b"} {
		assert.Error(t, api.ValidateTag(bad), bad)
	}
}
