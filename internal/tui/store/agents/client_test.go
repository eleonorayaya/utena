package agents_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type lister struct {
	states  []workspace.Entry
	listErr error
	agents  map[string]any
	mu      sync.Mutex
	asked   []string
	release chan struct{}
}

func (l *lister) List(context.Context, string) ([]workspace.Entry, error) {
	return l.states, l.listErr
}

func (l *lister) ListAgents(_ context.Context, server, ws string) ([]workspace.AgentEntry, error) {
	l.mu.Lock()
	l.asked = append(l.asked, server+"/"+ws)
	l.mu.Unlock()
	if l.release != nil {
		<-l.release
	}
	switch v := l.agents[ws].(type) {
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

func states(a, b, c string) []workspace.Entry {
	return []workspace.Entry{{Name: "a", State: a}, {Name: "b", State: b}, {Name: "c", State: c}}
}

func TestTheClientReadsOnlyTheRunningWorkspacesAgentsWithTheirQuestion(t *testing.T) {
	l := &lister{
		states: states(workspace.StateRunning, workspace.StateStopped, workspace.StateRunning),
		agents: map[string]any{
			"a": []workspace.AgentEntry{{Name: "lead", Kind: "claude", State: "idle"}},
			"c": []workspace.AgentEntry{{Name: "impl", Kind: "claude", State: "blocked", Question: "ok?"}},
		},
	}
	got, err := agents.NewClient(server(t), l, agents.Starter{}).List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []agents.Agent{
		{Workspace: "a", Name: "lead", Kind: "claude", State: "idle"},
		{Workspace: "c", Name: "impl", Kind: "claude", State: "blocked", Question: "ok?"},
	}, got)
	assert.ElementsMatch(t, []string{"h1/a", "h2/c"}, l.asked, "the stopped workspace is not asked")
}

func TestTheRunningWorkspacesAreReadInParallel(t *testing.T) {
	l := &lister{states: states(workspace.StateRunning, workspace.StateRunning, workspace.StateRunning), release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		_, _ = agents.NewClient(server(t), l, agents.Starter{}).List(t.Context())
		close(done)
	}()
	require.Eventually(t, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return len(l.asked) == 3
	}, 5*time.Second, time.Millisecond, "all three are asked before any answers")
	close(l.release)
	<-done
}

func TestOneWorkspaceThatCannotBeReadDoesNotHideTheOthers(t *testing.T) {
	l := &lister{
		states: states(workspace.StateRunning, workspace.StateStopped, workspace.StateRunning),
		agents: map[string]any{
			"a": []workspace.AgentEntry{{Name: "lead", Kind: "claude", State: "idle"}},
			"c": errors.New("rex down"),
		},
	}
	got, err := agents.NewClient(server(t), l, agents.Starter{}).List(t.Context())
	assert.EqualError(t, err, "rex down")
	assert.Equal(t, []agents.Agent{{Workspace: "a", Name: "lead", Kind: "claude", State: "idle"}}, got)
}

func TestAHostThatCannotBeReachedIsAnErrorAndTheOthersStillShow(t *testing.T) {
	l := &lister{
		states:  states(workspace.StateRunning, workspace.StateUnknown, workspace.StateUnknown),
		listErr: &workspace.HostsError{Failures: []workspace.HostFailure{{Host: "box", Err: errors.New("unreachable")}}},
		agents:  map[string]any{"a": []workspace.AgentEntry{{Name: "lead", Kind: "claude", State: "idle"}}},
	}
	got, err := agents.NewClient(server(t), l, agents.Starter{}).List(t.Context())
	assert.ErrorContains(t, err, "unreachable")
	assert.Len(t, got, 1)
}

type starter struct {
	calls  []string
	newErr error
}

func (s *starter) New(_ context.Context, server, host, name string) (string, error) {
	s.calls = append(s.calls, "new "+server+" "+host+" "+name)
	return "", s.newErr
}

func (s *starter) RunAgent(_ context.Context, server, ws, name, prompt, task string, kind workspace.Kind, _ workspace.LaunchOptions, _ []string, _ workspace.Claims, follow *workspace.FollowOptions) (string, *workspace.Turn, error) {
	s.calls = append(s.calls, "run "+server+" "+ws+" "+name+" "+kind.Name()+" "+prompt+" "+task)
	if follow != nil {
		s.calls = append(s.calls, "waits")
	}
	return name, nil, nil
}

func startWith(s *starter) agents.Client {
	return agents.NewClient(nil, nil, agents.Starter{Service: s, Server: func(_ context.Context, host string) (string, error) { return "srv-" + host, nil }})
}

func TestCreateMakesTheWorkspaceThenStartsTheAgentOnTheGoalWithThePromptAndDoesNotWait(t *testing.T) {
	s := &starter{}
	err := startWith(s).Create(t.Context(), agents.Request{Goal: "g1", Host: "h", Workspace: "w", Kind: "opencode", Name: "lead", Prompt: "go"})
	require.NoError(t, err)
	assert.Equal(t, []string{"new srv-h h w", "run srv-h w lead opencode go g1"}, s.calls)
}

func TestCreateStopsAtAFailedWorkspaceAndRefusesAnUnknownKind(t *testing.T) {
	s := &starter{newErr: errors.New("exists")}
	assert.EqualError(t, startWith(s).Create(t.Context(), agents.Request{Kind: "claude"}), "exists")
	assert.Len(t, s.calls, 1, "no agent after a failed workspace")
	s = &starter{}
	assert.Error(t, startWith(s).Create(t.Context(), agents.Request{Kind: "gpt"}))
	assert.Empty(t, s.calls)
}
