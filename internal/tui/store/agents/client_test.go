package agents_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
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
	sent    []string
	noWait  bool
	sendErr error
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

func (l *lister) AgentLog(_ context.Context, server, ws, name string) (string, error) {
	return server + "/" + ws + "." + name, nil
}

func (l *lister) SendAgent(_ context.Context, server, ws, name, prompt string, opts workspace.FollowOptions) (workspace.Turn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sent = append(l.sent, server+"/"+ws+"."+name+" "+prompt)
	l.noWait = opts.NoWait
	return workspace.Turn{}, l.sendErr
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
	return []workspace.Entry{{Name: "a", State: a, Endpoint: "h1"}, {Name: "b", State: b, Endpoint: "h1"}, {Name: "c", State: c, Endpoint: "h2"}}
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
		{Server: "h1", Workspace: "a", Name: "lead", Kind: "claude", State: "idle"},
		{Server: "h2", Workspace: "c", Name: "impl", Kind: "claude", State: "blocked", Question: "ok?"},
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
	assert.Equal(t, []agents.Agent{{Server: "h1", Workspace: "a", Name: "lead", Kind: "claude", State: "idle"}}, got)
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

// world is a utena server with one goal in the project p (repos a and b, on host h) and a starter that records
// what the workspace service is asked.
type world struct {
	calls      []string
	workspaces map[string]string // name -> host, on the server
	runErr     error
	checkErr   map[string]error
}

func (w *world) New(_ context.Context, server, host, name string) (string, error) {
	w.calls = append(w.calls, "new "+server+" "+host+" "+name)
	w.workspaces[name] = host
	return "", nil
}

func (w *world) Checkout(_ context.Context, server string, o workspace.CheckoutOptions) (string, error) {
	w.calls = append(w.calls, "checkout "+server+" "+o.Workspace+" "+o.Repo)
	return "", w.checkErr[o.Repo]
}

func (w *world) RunAgent(_ context.Context, server, ws, name, prompt, task string, kind workspace.Kind, _ workspace.LaunchOptions, _ []string, _ workspace.Claims, follow *workspace.FollowOptions) (string, *workspace.Turn, error) {
	w.calls = append(w.calls, "run "+server+" "+ws+" "+name+" "+kind.Name()+" "+prompt+" "+task)
	if follow != nil {
		w.calls = append(w.calls, "waits")
	}
	return name, nil, w.runErr
}

func (w *world) client(t *testing.T, projects []string) agents.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/workspaces/"):
			host, ok := w.workspaces[strings.TrimPrefix(r.URL.Path, "/workspaces/")]
			if !ok {
				rw.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(rw).Encode(apperror.Body{Error: apperror.Detail{Category: apperror.NotFound, Message: "no such workspace"}})
				return
			}
			_ = json.NewEncoder(rw).Encode(api.WorkspaceResponse{Workspace: api.Workspace{Name: "x", Host: host}})
		case r.URL.Path == "/work/g1":
			_ = json.NewEncoder(rw).Encode(api.WorkShowResponse{Item: api.WorkItem{ID: "g1", Projects: projects}})
		case r.URL.Path == "/hosts/h/projects":
			_ = json.NewEncoder(rw).Encode(api.ProjectListResponse{Projects: []api.Project{{Name: "p", Repos: []string{"a", "b"}}, {Name: "q", Repos: []string{"b", "c"}}}})
		default:
			http.NotFound(rw, r)
		}
	}))
	t.Cleanup(srv.Close)
	return agents.NewClient(api.NewClient(srv.URL, srv.Client(), 5*time.Second, 5*time.Second), nil, agents.Starter{
		Service: w,
		Server:  func(_ context.Context, host string) (string, error) { return "srv-" + host, nil },
	})
}

func newWorld() *world { return &world{workspaces: map[string]string{}, checkErr: map[string]error{}} }

var req = agents.Request{Goal: "g1", Host: "h", Workspace: "w", Kind: "opencode", Name: "lead", Prompt: "go"}

func TestCreateMakesTheWorkspaceChecksOutTheGoalsRepoOnceEachThenStartsTheAgentWithoutWaiting(t *testing.T) {
	w := newWorld()
	require.NoError(t, w.client(t, []string{"p", "q"}).Create(t.Context(), req))
	assert.Equal(t, []string{
		"new srv-h h w", "checkout srv-h w a", "checkout srv-h w b", "checkout srv-h w c",
		"run srv-h w lead opencode go g1",
	}, w.calls)
}

func TestAGoalInNoProjectHasNoRepos(t *testing.T) {
	w := newWorld()
	require.NoError(t, w.client(t, nil).Create(t.Context(), req))
	assert.Equal(t, []string{"new srv-h h w", "run srv-h w lead opencode go g1"}, w.calls)
}

func TestARetryAfterAFailedCheckoutUsesTheWorkspaceAndSkipsTheRepoItHas(t *testing.T) {
	w := newWorld()
	w.checkErr["b"] = errors.New("clone failed")
	err := w.client(t, []string{"p"}).Create(t.Context(), req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "workspace w exists, submit again")
	assert.Contains(t, err.Error(), "clone failed")

	w.calls = nil
	w.checkErr["a"] = &workspace.CheckedOutError{Repo: "a", Workspace: "w"}
	delete(w.checkErr, "b")
	require.NoError(t, w.client(t, []string{"p"}).Create(t.Context(), req))
	assert.Equal(t, []string{"checkout srv-h w a", "checkout srv-h w b", "run srv-h w lead opencode go g1"}, w.calls, "no second workspace")
}

func TestARetryAfterAFailedAgentUsesTheWorkspace(t *testing.T) {
	w := newWorld()
	w.runErr = errors.New("pane failed")
	err := w.client(t, nil).Create(t.Context(), req)
	assert.ErrorContains(t, err, "workspace w exists, submit again")

	w.calls, w.runErr = nil, nil
	require.NoError(t, w.client(t, nil).Create(t.Context(), req))
	assert.Equal(t, []string{"run srv-h w lead opencode go g1"}, w.calls)
}

func TestAWorkspaceOfThatNameOnAnotherHostIsRefusedBeforeAnythingIsDone(t *testing.T) {
	w := newWorld()
	w.workspaces["w"] = "other"
	assert.ErrorContains(t, w.client(t, nil).Create(t.Context(), req), "is on host other")
	assert.Empty(t, w.calls)
}

func TestARefusedAssignmentIsReportedAsSuchAndNeedsNoRetry(t *testing.T) {
	w := newWorld()
	w.runErr = &workspace.AssignRefused{Err: errors.New("taken")}
	err := w.client(t, nil).Create(t.Context(), req)
	var refused *workspace.AssignRefused
	require.ErrorAs(t, err, &refused)
	assert.NotContains(t, err.Error(), "submit again")
	assert.Equal(t, "lead runs in w but g1 was not assigned to it", agents.Created{Req: req, Err: err}.Message())
	assert.Equal(t, "Could not start lead in w", agents.Created{Req: req, Err: errors.New("x")}.Message())
}

func TestAPaneThatStartedButWasNotReadyIsNotToldToSubmitAgain(t *testing.T) {
	w := newWorld()
	w.runErr = &workspace.Error{Code: workspace.ExitRex, Err: &workspace.LeftRunning{Err: errors.New("ready: timed out")}}
	err := w.client(t, nil).Create(t.Context(), req)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "submit again")
	assert.Equal(t, "lead may be starting in w", agents.Created{Req: req, Err: err}.Message())
}

func TestAnUnknownKindIsRefusedBeforeAnythingIsDone(t *testing.T) {
	w := newWorld()
	bad := req
	bad.Kind = "gpt"
	assert.Error(t, w.client(t, nil).Create(t.Context(), bad))
	assert.Empty(t, w.calls)
}

func TestScreenAndSendGoToTheAgentsServerWithoutWaiting(t *testing.T) {
	l := &lister{}
	c := agents.NewClient(server(t), l, agents.Starter{})
	a := agents.Agent{Server: "h2", Workspace: "c", Name: "impl"}

	screen, err := c.Screen(t.Context(), a)
	require.NoError(t, err)
	assert.Equal(t, "h2/c.impl", screen)

	require.NoError(t, c.Send(t.Context(), a, "1"))
	assert.Equal(t, []string{"h2/c.impl 1"}, l.sent)
	assert.True(t, l.noWait)

	l.sendErr = errors.New("rex down")
	assert.EqualError(t, c.Send(t.Context(), a, "1"), "rex down")
}
