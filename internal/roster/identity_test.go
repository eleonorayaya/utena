package roster_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
)

func twoAgents(t *testing.T) (*api.Client, context.Context) {
	t.Helper()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	_, err := c.AddWorkspace(ctx, "demo", "box")
	require.NoError(t, err)
	_, err = c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "a", Kind: "claude", ConversationID: ptr("sess-a")})
	require.NoError(t, err)
	_, err = c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "oc", Kind: "opencode"})
	require.NoError(t, err)
	return c, ctx
}

func TestAgentToken_AClaudeAgentHoldsItsConversationIdAsSession(t *testing.T) {
	t.Parallel()
	c, ctx := twoAgents(t)

	out, err := c.AgentToken(ctx, "sess-a")

	require.NoError(t, err)
	assert.Equal(t, "demo.a", out.Agent)
	assert.Regexp(t, "^[0-9a-f]{64}$", out.Token)
	again, err := c.AgentToken(ctx, "sess-a")
	require.NoError(t, err)
	assert.Equal(t, out.Token, again.Token, "the token lives until the session changes")
}

func TestAgentToken_AnOpenCodeAgentHoldsItsConversationIdAsSession(t *testing.T) {
	t.Parallel()
	c, ctx := twoAgents(t)
	_, err := c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "oc2", Kind: "opencode", ConversationID: ptr("ses_0123456789abcdef0123456789abcdef")})
	require.NoError(t, err)

	out, err := c.AgentToken(ctx, "ses_0123456789abcdef0123456789abcdef")

	require.NoError(t, err)
	assert.Equal(t, "demo.oc2", out.Agent)
}

func TestAgentToken_ASessionNoAgentHoldsIsNotFound(t *testing.T) {
	t.Parallel()
	c, ctx := twoAgents(t)

	_, err := c.AgentToken(ctx, "nobody")
	assert.Equal(t, apperror.NotFound, category(t, err))
	_, err = c.AgentToken(ctx, "")
	assert.Equal(t, apperror.Invalid, category(t, err))
}

func TestRecordAgentSession_ReplacesTheSessionAndTheOldTokenStopsBeingIssued(t *testing.T) {
	t.Parallel()
	c, ctx := twoAgents(t)

	require.NoError(t, c.RecordAgentSession(ctx, "demo", "oc", "ses_1"))
	first, err := c.AgentToken(ctx, "ses_1")
	require.NoError(t, err)
	require.NoError(t, c.RecordAgentSession(ctx, "demo", "oc", "ses_2"))

	second, err := c.AgentToken(ctx, "ses_2")
	require.NoError(t, err)
	assert.Equal(t, "demo.oc", second.Agent)
	assert.NotEqual(t, first.Token, second.Token)
	_, err = c.AgentToken(ctx, "ses_1")
	assert.Equal(t, apperror.NotFound, category(t, err), "the old session is no agent's")
}

func TestRecordAgentSession_IsRefusedForAnAgentAnUnknownAgentAndASessionAnotherHolds(t *testing.T) {
	t.Parallel()
	c, ctx := twoAgents(t)

	assert.Equal(t, apperror.Forbidden, category(t, c.As("demo", "a", "").RecordAgentSession(ctx, "demo", "oc", "ses_x")), "an agent may not record")
	assert.Equal(t, apperror.NotFound, category(t, c.RecordAgentSession(ctx, "demo", "ghost", "ses_x")))
	assert.Equal(t, apperror.NotFound, category(t, c.RecordAgentSession(ctx, "nows", "oc", "ses_x")))
	assert.Equal(t, apperror.Conflict, category(t, c.RecordAgentSession(ctx, "demo", "oc", "sess-a")), "another agent holds it")
	assert.Equal(t, apperror.Invalid, category(t, c.RecordAgentSession(ctx, "demo", "oc", "")))
}

func TestAgentToken_ListsNeverCarryTheSessionId(t *testing.T) {
	t.Parallel()
	c, ctx := twoAgents(t)
	require.NoError(t, c.RecordAgentSession(ctx, "demo", "oc", "ses_secret"))

	list, err := c.ListAgents(ctx, "demo")

	require.NoError(t, err)
	for _, a := range list {
		assert.NotContains(t, a.Launch, "ses_secret")
		if a.Name == "oc" {
			assert.Nil(t, a.ConversationID)
		}
	}
	assert.Equal(t, ptr("sess-a"), list[0].ConversationID, "the conversation id is what it was")
}
