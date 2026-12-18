package roster

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/model"
)

type fakeWorkspace struct {
	row      model.Workspace
	host     string
	endpoint string
}

type fakeAgent struct {
	row  model.Agent
	tags []string
}

type FakeRoster struct {
	mu         sync.Mutex
	signer     *identity.Signer
	workspaces []fakeWorkspace
	agents     []fakeAgent
	calls      []string
	fail       error
}

func NewFakeRoster(signer *identity.Signer) *FakeRoster { return &FakeRoster{signer: signer} }

func (f *FakeRoster) Fail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakeRoster) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *FakeRoster) enter(call string) error {
	f.calls = append(f.calls, call)
	return f.fail
}

func (f *FakeRoster) AddWorkspace(name, hostName, endpoint string) model.Workspace {
	f.mu.Lock()
	defer f.mu.Unlock()
	w := model.Workspace{ID: model.NewID(), Name: name, HostID: "host-" + hostName}
	f.workspaces = append(f.workspaces, fakeWorkspace{row: w, host: hostName, endpoint: endpoint})
	return w
}

func (f *FakeRoster) AddAgent(workspace, name, kind, session string, tags ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.find(workspace)
	if i < 0 {
		panic("roster fake: no workspace " + workspace)
	}
	a := model.Agent{ID: model.NewID(), WorkspaceID: f.workspaces[i].row.ID, Name: name, Kind: kind, SessionID: session}
	f.agents = append(f.agents, fakeAgent{row: a, tags: slices.Clone(tags)})
}

func (f *FakeRoster) find(name string) int {
	return slices.IndexFunc(f.workspaces, func(w fakeWorkspace) bool { return w.row.Name == name })
}

func (f *FakeRoster) workspace(name string) (model.Workspace, error) {
	i := f.find(name)
	if i < 0 {
		return model.Workspace{}, notOnServer(name)
	}
	return f.workspaces[i].row, nil
}

func (f *FakeRoster) Find(_ context.Context, name string) (model.Workspace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("find"); err != nil {
		return model.Workspace{}, err
	}
	return f.workspace(name)
}

func (f *FakeRoster) ByIDs(_ context.Context, ids []string) (map[string]model.Workspace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("byids"); err != nil {
		return nil, err
	}
	out := map[string]model.Workspace{}
	for _, w := range f.workspaces {
		if slices.Contains(ids, w.row.ID) {
			out[w.row.ID] = w.row
		}
	}
	return out, nil
}

func (f *FakeRoster) ListWorkspaces(_ context.Context) ([]api.Workspace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("listworkspaces"); err != nil {
		return nil, err
	}
	out := make([]api.Workspace, 0, len(f.workspaces))
	for _, w := range f.workspaces {
		out = append(out, api.Workspace{Name: w.row.Name, Host: w.host, Endpoint: w.endpoint})
	}
	slices.SortFunc(out, func(a, b api.Workspace) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (f *FakeRoster) ListAgents(_ context.Context, workspace string) ([]api.Agent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("listagents"); err != nil {
		return nil, err
	}
	w, err := f.workspace(workspace)
	if err != nil {
		return nil, err
	}
	var rows []fakeAgent
	for _, a := range f.agents {
		if a.row.WorkspaceID == w.ID {
			rows = append(rows, a)
		}
	}
	slices.SortFunc(rows, func(a, b fakeAgent) int { return strings.Compare(a.row.Name, b.row.Name) })
	out := make([]api.Agent, 0, len(rows))
	for _, a := range rows {
		tags := slices.Clone(a.tags)
		slices.Sort(tags)
		out = append(out, toAgent(a.row, tags))
	}
	return out, nil
}

func (f *FakeRoster) CheckToken(_ context.Context, workspace, agent, presented string) (identity.Outcome, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.enter("checktoken"); err != nil {
		return "", err
	}
	w, err := f.workspace(workspace)
	if err != nil {
		return "", err
	}
	for _, a := range f.agents {
		if a.row.WorkspaceID == w.ID && a.row.Name == agent {
			return f.signer.Check(workspace, agent, a.row.SessionID, presented), nil
		}
	}
	return identity.Wrong, nil
}
