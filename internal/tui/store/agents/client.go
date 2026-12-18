package agents

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type Agent struct {
	Workspace string
	Name      string
	Kind      string
	State     string
	Question  string
}

type Client interface {
	List(ctx context.Context) ([]Agent, error)
}

type Lister interface {
	List(ctx context.Context, host string) ([]workspace.Entry, error)
	ListAgents(ctx context.Context, server, ws string) ([]workspace.AgentEntry, error)
}

type real struct {
	api    *api.Client
	lister Lister
}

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
