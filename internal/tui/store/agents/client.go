package agents

import (
	"context"
	"errors"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// Agent is one agent of a workspace as the TUI shows it.
type Agent struct {
	Workspace string
	Name      string
	Kind      string
	// State is the Rex state of the agent's pane: running, idle, blocked, error, stuck, unknown or stopped.
	State string
	// Question is what a blocked agent asks; empty when it is not blocked.
	Question string
}

// Client is what the store needs from the server and Rex. NewClient is the real one; tests use tuitest.FakeAgents.
type Client interface {
	// List reads the agents of every running workspace.
	List(ctx context.Context) ([]Agent, error)
}

// Lister reads one workspace's agents and their state through Rex, as utena agent ls does.
type Lister interface {
	ListAgents(ctx context.Context, server, ws string) ([]workspace.AgentEntry, error)
}

type real struct {
	api    *api.Client
	lister Lister
}

// NewClient is the Client that lists the server's workspaces and reads each one's agents through l.
func NewClient(c *api.Client, l Lister) Client { return real{api: c, lister: l} }

func (r real) List(ctx context.Context) ([]Agent, error) {
	workspaces, err := r.api.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	var out []Agent
	var errs []error
	for _, w := range workspaces {
		entries, err := r.lister.ListAgents(ctx, w.Endpoint, w.Name)
		var werr *workspace.Error
		if errors.As(err, &werr) && werr.Code == workspace.ExitNoHost {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, e := range entries {
			out = append(out, Agent{Workspace: w.Name, Name: e.Name, Kind: e.Kind, State: e.State, Question: e.Question})
		}
	}
	return out, errors.Join(errs...)
}
