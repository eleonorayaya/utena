package testsupport

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/server"
)

type Stores struct {
	Hosts       *host.FakeStore
	Roster      *roster.FakeRoster
	Projects    *assignment.FakeProjects
	People      *assignment.FakePeople
	Assignments *assignment.FakeStore
	Grants      *grant.FakeStore
}

func NewStores() Stores {
	return Stores{
		Hosts:       host.NewFakeStore(),
		Roster:      roster.NewFakeRoster(identity.NewSigner(IdentityKey)),
		Projects:    assignment.NewFakeProjects(),
		People:      assignment.NewFakePeople(),
		Assignments: assignment.NewFakeStore(),
		Grants:      grant.NewFakeStore(),
	}
}

type AssignmentServer struct {
	URL     string
	HTTP    *http.Client
	Work    *FakeWork
	Stores  Stores
	Service *assignment.Service
}

func NewAssignmentServer(t testing.TB, s Settings, w *FakeWork) *AssignmentServer {
	t.Helper()
	return NewAssignmentServerOn(t, s, w, NewStores())
}

func NewAssignmentServerOn(t testing.TB, s Settings, w *FakeWork, st Stores) *AssignmentServer {
	t.Helper()
	logger := Logger()
	if s.Log != nil {
		logger = slog.New(slog.NewTextHandler(s.Log, nil))
	}
	mode := grant.Mode(s.Permissions)
	if mode == "" {
		mode = defaultMode()
	}
	svc := assignment.NewService(st.Assignments, host.NewService(st.Hosts), st.Roster, st.Projects, w.Client, st.People, st.Grants, grant.NewChecker(st.Grants, mode, logger)).WithLogger(logger).WithAgentTokens(identity.Mode(s.AgentTokens))
	srv := httptest.NewServer(server.NewHandler(logger, Token, assignment.NewController(svc, logger), assignment.NewWorkController(svc, logger), assignment.NewWhoamiController(svc, logger)))
	t.Cleanup(srv.Close)
	return &AssignmentServer{URL: srv.URL, HTTP: HTTPClient(srv.URL), Work: w, Stores: st, Service: svc}
}

func (a *AssignmentServer) AddHost(t testing.TB, name string) {
	t.Helper()
	require.NoError(t, a.Stores.Hosts.Create(context.Background(), &model.Host{ID: "host-" + name, Name: name, Endpoint: "unix:///" + name}))
}

func (a *AssignmentServer) AddWorkspace(name, host string) {
	a.Stores.Roster.AddWorkspace(name, host, "unix:///"+host)
}

func (a *AssignmentServer) AddAgent(workspace, name string, tags ...string) {
	a.Stores.Roster.AddAgent(workspace, name, "claude", "c-"+name, tags...)
}

func (a *AssignmentServer) AddProject(name, host string) {
	a.Stores.Projects.Add(model.Project{Name: name, Prefix: api.DefaultProjectPrefix(name), HostID: "host-" + host})
	a.Stores.Grants.AddProject(name)
}
