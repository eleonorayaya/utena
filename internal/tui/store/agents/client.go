package agents

import (
	"context"
	"errors"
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
}

// Lister is the workspace service as the client uses it: which workspaces run, and one workspace's agents.
type Lister interface {
	List(ctx context.Context, host string) ([]workspace.Entry, error)
	ListAgents(ctx context.Context, server, ws string) ([]workspace.AgentEntry, error)
}

type real struct {
	api    *api.Client
	lister Lister
}

// NewClient is the Client for the server's workspaces: it skips the stopped ones and reads the running ones in
// parallel.
func NewClient(c *api.Client, l Lister) Client { return real{api: c, lister: l} }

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
