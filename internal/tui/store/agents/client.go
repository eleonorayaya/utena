package agents

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// Agent is one agent of a workspace as the TUI shows it. State is the state Rex reports for its pane (idle, working,
// blocked, done, error, stuck), "stopped" when it has no pane and "unknown" when Rex reports none; Question is what a blocked agent asks, empty otherwise.
type Agent struct {
	Workspace string
	Name      string
	Kind      string
	State     string
	Question  string
}

// Client is what the store needs from the server and Rex. NewClient is the real one; tests use tuitest.FakeAgents.
type Client interface {
	// List reads the agents of the running workspaces. When some workspaces cannot be read it returns the agents of the
	// others with the error.
	List(ctx context.Context) ([]Agent, error)
	// Create creates the request's workspace on its host, starts the agent in it with the prompt and assigns it
	// the goal.
	Create(ctx context.Context, req Request) error
}

// Lister is the workspace service as the client uses it: which workspaces run, and one workspace's agents.
type Lister interface {
	List(ctx context.Context, host string) ([]workspace.Entry, error)
	ListAgents(ctx context.Context, server, ws string) ([]workspace.AgentEntry, error)
}

// Starter is what Create needs: the workspace service, the Rex server of a host (empty for this machine's own)
// and the claims the service releases through when a start fails.
type Starter struct {
	Service interface {
		New(ctx context.Context, server, host, name string) (string, error)
		RunAgent(ctx context.Context, server, ws, name, prompt, task string, kind workspace.Kind, opts workspace.LaunchOptions, tags []string, claims workspace.Claims, follow *workspace.FollowOptions) (string, *workspace.Turn, error)
	}
	Server func(ctx context.Context, host string) (string, error)
	Claims workspace.Claims
}

type real struct {
	api     *api.Client
	lister  Lister
	starter Starter
}

// NewClient is the Client for the server's workspaces: it skips the stopped ones and reads the running ones in
// parallel.
func NewClient(c *api.Client, l Lister, s Starter) Client { return real{api: c, lister: l, starter: s} }

// Create is workspace new, then agent new with the goal as its task, as the CLI does. A goal the server refuses
// to assign fails the call, with the agent left running.
func (r real) Create(ctx context.Context, req Request) error {
	kind, ok := workspace.KindNamed(req.Kind)
	if !ok {
		return fmt.Errorf("the kind is claude or opencode, not %q", req.Kind)
	}
	server, err := r.starter.Server(ctx, req.Host)
	if err != nil {
		return err
	}
	if _, err := r.starter.Service.New(ctx, server, req.Host, req.Workspace); err != nil {
		return err
	}
	_, _, err = r.starter.Service.RunAgent(ctx, server, req.Workspace, req.Name, req.Prompt, req.Goal, kind, workspace.LaunchOptions{}, nil, r.starter.Claims, nil)
	return err
}

func (r real) List(ctx context.Context) ([]Agent, error) {
	workspaces, err := r.api.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	states, err := r.lister.List(ctx, "")
	errs := []error{}
	if err != nil {
		var hosts *workspace.HostsError
		if !errors.As(err, &hosts) {
			return nil, err
		}
		errs = append(errs, err)
	}
	running := map[string]bool{}
	for _, e := range states {
		running[e.Name] = e.State == workspace.StateRunning
	}

	found := make([][]Agent, len(workspaces))
	failed := make([]error, len(workspaces))
	var wg sync.WaitGroup
	for i, w := range workspaces {
		if !running[w.Name] {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			entries, err := r.lister.ListAgents(ctx, w.Endpoint, w.Name)
			failed[i] = err
			for _, e := range entries {
				found[i] = append(found[i], Agent{Workspace: w.Name, Name: e.Name, Kind: e.Kind, State: e.State, Question: e.Question})
			}
		}()
	}
	wg.Wait()
	return slices.Concat(found...), errors.Join(append(errs, failed...)...)
}
