package roster_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func newClient(t *testing.T) (*testsupport.UtenaServer, *api.Client) {
	t.Helper()
	utena := testsupport.NewUtenaServer(t)
	return utena, api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)
}

func category(t *testing.T, err error) apperror.Category {
	t.Helper()
	var apiErr *api.Error
	require.ErrorAs(t, err, &apiErr)
	return apiErr.Category
}

func addHost(t *testing.T, c *api.Client, name, endpoint string) {
	t.Helper()
	_, err := c.AddHost(context.Background(), name, endpoint)
	require.NoError(t, err)
}

func TestWorkspaces_CreateGetAndListCarryTheHostNameAndEndpoint(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s/box")

	created, err := c.AddWorkspace(ctx, "demo", "box")
	require.NoError(t, err)
	got, err := c.GetWorkspace(ctx, "demo")
	require.NoError(t, err)
	list, err := c.ListWorkspaces(ctx)
	require.NoError(t, err)

	want := api.Workspace{Name: "demo", Host: "box", Endpoint: "unix:///s/box"}
	assert.Equal(t, want, created)
	assert.Equal(t, want, got)
	assert.Equal(t, []api.Workspace{want}, list)
}

func TestStore_Workspaces_CreateOfAnExistingNameIsAConflictAcrossHosts(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "a", "unix:///a")
	addHost(t, c, "b", "unix:///b")
	_, err := c.AddWorkspace(ctx, "demo", "a")
	require.NoError(t, err)

	_, err = c.AddWorkspace(ctx, "demo", "b")

	assert.Equal(t, apperror.Conflict, category(t, err))
	got, err := c.GetWorkspace(ctx, "demo")
	require.NoError(t, err)
	assert.Equal(t, "a", got.Host)
}

func TestWorkspaces_CreateWithAnUnknownHostOrABadNameIsInvalid(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")

	_, err := c.AddWorkspace(ctx, "demo", "nope")
	require.Error(t, err)
	assert.Equal(t, apperror.Invalid, category(t, err))
	assert.Contains(t, err.Error(), "host nope is not on the utena server")

	_, err = c.AddWorkspace(ctx, "Bad_Name", "box")
	assert.Equal(t, apperror.Invalid, category(t, err))

	list, err := c.ListWorkspaces(ctx)
	require.NoError(t, err)
	assert.Empty(t, list)
}

func TestWorkspaces_AMissingWorkspaceIsNotFoundOnGetAndOnDelete(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()

	_, err := c.GetWorkspace(ctx, "ghost")
	assert.Equal(t, apperror.NotFound, category(t, err))
	err = c.RemoveWorkspace(ctx, "ghost")
	assert.Equal(t, apperror.NotFound, category(t, err))
	_, err = c.ListAgents(ctx, "ghost")
	assert.Equal(t, apperror.NotFound, category(t, err))
	_, err = c.AddAgent(ctx, "ghost", api.CreateAgentRequest{Name: "a", Kind: "claude"})
	assert.Equal(t, apperror.NotFound, category(t, err))
	err = c.RemoveAgent(ctx, "ghost", "a")
	assert.Equal(t, apperror.NotFound, category(t, err))
}

func TestStore_Workspaces_ListIsInByteOrderOfName(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	for _, name := range []string{"a1", "a-2", "b", "a"} {
		_, err := c.AddWorkspace(ctx, name, "box")
		require.NoError(t, err)
	}

	list, err := c.ListWorkspaces(ctx)

	require.NoError(t, err)
	var names []string
	for _, w := range list {
		names = append(names, w.Name)
	}
	assert.Equal(t, []string{"a", "a-2", "a1", "b"}, names)
}

func TestStore_Workspaces_DeletingOneDeletesItsAgentsAndNoOthers(t *testing.T) {
	t.Parallel()
	utena, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	for _, ws := range []string{"one", "two"} {
		_, err := c.AddWorkspace(ctx, ws, "box")
		require.NoError(t, err)
		_, err = c.AddAgent(ctx, ws, api.CreateAgentRequest{Name: "impl", Kind: "claude", ConversationID: ptr("c-" + ws)})
		require.NoError(t, err)
	}

	require.NoError(t, c.RemoveWorkspace(ctx, "one"))

	var names []string
	require.NoError(t, utena.DB.Gorm().Raw("SELECT w.name FROM agents a JOIN workspaces w ON w.id = a.workspace_id").Scan(&names).Error)
	assert.Equal(t, []string{"two"}, names)
	assert.Equal(t, apperror.NotFound, category(t, c.RemoveWorkspace(ctx, "one")))
}

func ptr(s string) *string { return &s }

func TestAgents_CreateListAndDeleteByName(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	_, err := c.AddWorkspace(ctx, "demo", "box")
	require.NoError(t, err)
	for _, name := range []string{"b", "a1", "a-2"} {
		_, err := c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: name, Kind: "claude", ConversationID: ptr("id-" + name)})
		require.NoError(t, err)
	}
	_, err = c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: "oc1", Kind: "opencode"})
	require.NoError(t, err)

	list, err := c.ListAgents(ctx, "demo")
	require.NoError(t, err)
	var names []string
	for _, a := range list {
		names = append(names, a.Name)
	}
	assert.Equal(t, []string{"a-2", "a1", "b", "oc1"}, names)
	assert.Equal(t, "opencode", list[3].Kind)
	assert.Nil(t, list[3].ConversationID)
	assert.Equal(t, ptr("id-a-2"), list[0].ConversationID)

	require.NoError(t, c.RemoveAgent(ctx, "demo", "a1"))
	assert.Equal(t, apperror.NotFound, category(t, c.RemoveAgent(ctx, "demo", "a1")))
	list, err = c.ListAgents(ctx, "demo")
	require.NoError(t, err)
	assert.Len(t, list, 3)
}

func TestStore_Agents_ADuplicateNameInOneWorkspaceIsAConflictButAnotherWorkspaceIsFine(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	for _, ws := range []string{"one", "two"} {
		_, err := c.AddWorkspace(ctx, ws, "box")
		require.NoError(t, err)
	}
	req := api.CreateAgentRequest{Name: "impl", Kind: "claude", ConversationID: ptr("c-one")}
	_, err := c.AddAgent(ctx, "one", req)
	require.NoError(t, err)

	_, err = c.AddAgent(ctx, "one", req)
	assert.Equal(t, apperror.Conflict, category(t, err))
	req.ConversationID = ptr("c-two")
	_, err = c.AddAgent(ctx, "two", req)
	assert.NoError(t, err)
}

func TestAgents_BadKindNameConversationOrLaunchIsInvalid(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	_, err := c.AddWorkspace(ctx, "demo", "box")
	require.NoError(t, err)

	for name, req := range map[string]api.CreateAgentRequest{
		"kind":         {Name: "a", Kind: "gpt"},
		"empty kind":   {Name: "a"},
		"name":         {Name: "A_b", Kind: "claude"},
		"empty id":     {Name: "a", Kind: "claude", ConversationID: ptr("")},
		"launch array": {Name: "a", Kind: "claude", Launch: json.RawMessage("[1]")},
		"launch text":  {Name: "a", Kind: "claude", Launch: json.RawMessage(`"x"`)},
	} {
		_, err := c.AddAgent(ctx, "demo", req)
		require.Error(t, err, name)
		assert.Equal(t, apperror.Invalid, category(t, err), name)
	}
	list, err := c.ListAgents(ctx, "demo")
	require.NoError(t, err)
	assert.Empty(t, list)
}

func TestAgents_LaunchIsStoredAsOpaqueJSONAndKeepsUnknownKeys(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	_, err := c.AddWorkspace(ctx, "demo", "box")
	require.NoError(t, err)
	full := json.RawMessage(`{"model":"opus","args":["--verbose","x y"],"future":{"k":[1,2]}}`)
	for name, launch := range map[string]json.RawMessage{
		"full":    full,
		"empty":   json.RawMessage("{}"),
		"omitted": nil,
		"null":    json.RawMessage("null"),
	} {
		_, err := c.AddAgent(ctx, "demo", api.CreateAgentRequest{Name: name, Kind: "claude", ConversationID: ptr("c-" + name), Launch: launch})
		require.NoError(t, err, name)
	}

	list, err := c.ListAgents(ctx, "demo")

	require.NoError(t, err)
	got := map[string]string{}
	for _, a := range list {
		got[a.Name] = string(a.Launch)
	}
	assert.JSONEq(t, string(full), got["full"])
	assert.JSONEq(t, "{}", got["empty"])
	assert.JSONEq(t, "{}", got["omitted"])
	assert.JSONEq(t, "{}", got["null"])
}

func TestStore_Hosts_ADeleteIsRefusedWhileAWorkspaceUsesIt(t *testing.T) {
	t.Parallel()
	_, c := newClient(t)
	ctx := context.Background()
	addHost(t, c, "box", "unix:///s")
	_, err := c.AddWorkspace(ctx, "demo", "box")
	require.NoError(t, err)

	err = c.RemoveHost(ctx, "box")

	assert.Equal(t, apperror.Conflict, category(t, err))
}
