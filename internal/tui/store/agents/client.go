package agents

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/workspace"
)

// Agent is one agent of a workspace as the TUI shows it. State is the state Rex reports for its pane (idle, working,
// blocked, done, error, stuck), "stopped" when it has no pane and "unknown" when Rex reports none; Question is what a blocked agent asks, empty otherwise. Server is the Rex server of its workspace.
type Agent struct {
	Server    string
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
	// Screen reads what the agent's pane shows.
	Screen(ctx context.Context, a Agent) (string, error)
	// Send types text into the agent's pane, as utena agent send does, and returns once the agent has taken it.
	Send(ctx context.Context, a Agent, text string) error
}

// Lister is the workspace service as the client uses it: which workspaces run, and one workspace's agents.
type Lister interface {
	List(ctx context.Context, host string) ([]workspace.Entry, error)
	ListAgents(ctx context.Context, server, ws string) ([]workspace.AgentEntry, error)
	AgentLog(ctx context.Context, server, ws, name string) (string, error)
	SendAgent(ctx context.Context, server, ws, name, prompt string, opts workspace.FollowOptions) (workspace.Turn, error)
}

// Starter is what Create needs: the workspace service, the Rex server of a host (empty for this machine's own)
// and the claims the service releases through when a start fails.
type Starter struct {
	Service interface {
		New(ctx context.Context, server, host, name string) (string, error)
		Checkout(ctx context.Context, server string, opts workspace.CheckoutOptions) (string, error)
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

// Create is workspace new, a checkout of each repo of the goal's projects, then agent new with the goal as its
// task, as the CLI does; it does not wait for the agent's turn. A workspace of this name on this host that an
// earlier try left is used as it is, and a repo it already has is skipped, so a failed Create can be tried again.
// Nothing is created before the goal's repos are known. A refused assignment returns *workspace.AssignRefused with
// the agent running; a pane that started but did not get ready returns *workspace.LeftRunning, which no retry fixes.
func (r real) Create(ctx context.Context, req Request) error {
	kind, ok := workspace.KindNamed(req.Kind)
	if !ok {
		return fmt.Errorf("the kind is claude or opencode, not %q", req.Kind)
	}
	server, err := r.starter.Server(ctx, req.Host)
	if err != nil {
		return err
	}
	repos, err := r.repos(ctx, req)
	if err != nil {
		return err
	}
	existing, err := r.api.GetWorkspace(ctx, req.Workspace)
	var apiErr *api.Error
	switch {
	case err == nil && existing.Host != req.Host:
		return fmt.Errorf("workspace %s is on host %s", req.Workspace, existing.Host)
	case errors.As(err, &apiErr) && apiErr.Category == apperror.NotFound:
		if _, err := r.starter.Service.New(ctx, server, req.Host, req.Workspace); err != nil {
			return err
		}
	case err != nil:
		return err
	}
	retry := func(err error) error {
		return fmt.Errorf("workspace %s exists, submit again to use it: %w", req.Workspace, err)
	}
	for _, repo := range repos {
		_, err := r.starter.Service.Checkout(ctx, server, workspace.CheckoutOptions{Workspace: req.Workspace, Repo: repo})
		var done *workspace.CheckedOutError
		if err != nil && !errors.As(err, &done) {
			return retry(err)
		}
	}
	_, _, err = r.starter.Service.RunAgent(ctx, server, req.Workspace, req.Name, req.Prompt, req.Goal, kind, workspace.LaunchOptions{}, nil, r.starter.Claims, nil)
	var refused *workspace.AssignRefused
	var left *workspace.LeftRunning
	if err != nil && !errors.As(err, &refused) && !errors.As(err, &left) {
		return retry(err)
	}
	return err
}

// repos are the repos of the projects the goal is in, each once, as the host's project records list them.
func (r real) repos(ctx context.Context, req Request) ([]string, error) {
	shown, err := r.api.ShowWork(ctx, req.Goal)
	if err != nil {
		return nil, err
	}
	if len(shown.Item.Projects) == 0 {
		return nil, nil
	}
	projects, err := r.api.ListProjects(ctx, req.Host)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range shown.Item.Projects {
		i := slices.IndexFunc(projects, func(p api.Project) bool { return p.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("project %s is not on host %s", name, req.Host)
		}
		for _, repo := range projects[i].Repos {
			if !slices.Contains(out, repo) {
				out = append(out, repo)
			}
		}
	}
	return out, nil
}

func (r real) Screen(ctx context.Context, a Agent) (string, error) {
	return r.lister.AgentLog(ctx, a.Server, a.Workspace, a.Name)
}

func (r real) Send(ctx context.Context, a Agent, text string) error {
	_, err := r.lister.SendAgent(ctx, a.Server, a.Workspace, a.Name, text, workspace.FollowOptions{NoWait: true})
	return err
}

func (r real) List(ctx context.Context) ([]Agent, error) {
	workspaces, err := r.lister.List(ctx, "")
	var errs []error
	if err != nil {
		var hosts *workspace.HostsError
		if !errors.As(err, &hosts) {
			return nil, err
		}
		errs = append(errs, err)
	}

	found := make([][]Agent, len(workspaces))
	failed := make([]error, len(workspaces))
	var wg sync.WaitGroup
	for i, w := range workspaces {
		if w.State != workspace.StateRunning {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			entries, err := r.lister.ListAgents(ctx, w.Endpoint, w.Name)
			failed[i] = err
			for _, e := range entries {
				found[i] = append(found[i], Agent{Server: w.Endpoint, Workspace: w.Name, Name: e.Name, Kind: e.Kind, State: e.State, Question: e.Question})
			}
		}()
	}
	wg.Wait()
	return slices.Concat(found...), errors.Join(append(errs, failed...)...)
}
