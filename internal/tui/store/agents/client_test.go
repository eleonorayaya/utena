package agents_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type lister map[string]any

func (l lister) ListAgents(_ context.Context, server, ws string) ([]workspace.AgentEntry, error) {
	switch v := l[server+"/"+ws].(type) {
	case error:
		return nil, v
	case []workspace.AgentEntry:
		return v, nil
	}
	return nil, nil
}

func server(t *testing.T) *api.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workspaces" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(api.WorkspaceListResponse{Workspaces: []api.Workspace{
			{Name: "a", Endpoint: "h1"}, {Name: "b", Endpoint: "h1"}, {Name: "c", Endpoint: "h2"},
		}})
	}))
	t.Cleanup(srv.Close)
	return api.NewClient(srv.URL, srv.Client(), 5*time.Second, 5*time.Second)
}

func TestTheClientListsEveryRunningWorkspacesAgentsWithTheirQuestion(t *testing.T) {
	c := agents.NewClient(server(t), lister{
		"h1/a": []workspace.AgentEntry{{Name: "lead", Kind: "claude", State: "idle"}},
		"h1/b": &workspace.Error{Code: workspace.ExitNoHost, Err: errors.New("not running")},
		"h2/c": []workspace.AgentEntry{{Name: "impl", Kind: "claude", State: "blocked", Question: "ok?"}},
	})
	got, err := c.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []agents.Agent{
		{Workspace: "a", Name: "lead", Kind: "claude", State: "idle"},
		{Workspace: "c", Name: "impl", Kind: "claude", State: "blocked", Question: "ok?"},
	}, got, "a workspace that is not running is skipped")
}

func TestTheClientReportsAWorkspaceItCouldNotRead(t *testing.T) {
	c := agents.NewClient(server(t), lister{"h2/c": errors.New("rex down")})
	_, err := c.List(t.Context())
	assert.EqualError(t, err, "rex down")
}
