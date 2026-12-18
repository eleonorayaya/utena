package testsupport

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/server"
	"github.com/eleonorayaya/utena/internal/work"
)

var Token = strings.Repeat("t", 32)

const ArtifactMaxSize = 1 << 20

func HTTPClient(url string) *http.Client {
	// Its own transport: httptest.Server.Close closes the idle connections of http.DefaultTransport, which would break a request another parallel test has in flight.
	client, err := api.NewTokenClient(url, Token, http.DefaultTransport.(*http.Transport).Clone())
	if err != nil {
		panic(err)
	}
	return client
}

type Work struct {
	Shim     *bd.Shim
	Settings config.Work
	Exec     *bd.Exec
	Client   *work.Client
}

type WorkOptions struct {
	Settings   *config.Work
	Unprepared bool
	Dial       func(ctx context.Context, addr string) error
}

// fakeGoalIDs numbers goals ut-1, ut-2 and so on, the way the project counter does.
func fakeGoalIDs() func(context.Context, string) (string, error) {
	var n atomic.Int64
	return func(context.Context, string) (string, error) {
		return fmt.Sprintf("ut-%d", n.Add(1)), nil
	}
}

func NewWork(t testing.TB) *Work { return NewWorkWith(t, WorkOptions{}) }

func NewWorkWith(t testing.TB, o WorkOptions) *Work {
	t.Helper()
	shim := bd.NewShim(t)
	w := config.Work{Dir: t.TempDir(), SharedDir: t.TempDir(), Port: 34567, Timeout: "30s"}
	if o.Settings != nil {
		w = *o.Settings
	}
	if !o.Unprepared {
		require.NoError(t, os.MkdirAll(filepath.Join(w.Dir, ".beads"), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(w.Dir, ".beads", "metadata.json"), []byte(`{"dolt_database":"ut"}`), 0o600))
	}
	shim.Reply("[]", "", 0)
	dial := o.Dial
	if dial == nil {
		dial = func(context.Context, string) error { return nil }
	}
	x, err := bd.NewExec(shim.Path(), w.Resolve(""), []string{"PATH=" + os.Getenv("PATH")}, dial)
	require.NoError(t, err)
	return &Work{Shim: shim, Settings: w.Resolve(""), Exec: x, Client: work.NewClient(x, w.TimeoutValue()).WithGoalIDs(fakeGoalIDs())}
}

type UtenaServer struct {
	URL string
	// DatabaseURL is the database's URL (Postgres) or path (SQLite), for a command run against it.
	DatabaseURL string
	DB          *database.DB
	HTTP        *http.Client
	Work        *Work

	srv *httptest.Server
}

func NewUtenaServer(t testing.TB) *UtenaServer {
	t.Helper()
	return NewUtenaServerWith(t, Settings{})
}

func NewUtenaServerWith(t testing.TB, s Settings) *UtenaServer {
	t.Helper()
	return NewUtenaServerOn(t, s, NewWork(t))
}

func NewUtenaServerOn(t testing.TB, s Settings, w *Work) *UtenaServer {
	t.Helper()
	dbURL := NewDatabaseURL(t)
	db := OpenURL(t, dbURL, s)
	require.NoError(t, db.Migrate(context.Background(), Logger()))
	logger := Logger()
	if s.Log != nil {
		logger = slog.New(slog.NewTextHandler(s.Log, nil))
	}
	mode := grant.Mode(s.Permissions)
	if mode == "" {
		mode = defaultMode()
	}
	srv := httptest.NewServer(server.NewHandler(logger, Token, ControllersFor(db, logger, w.Client, artifact.NewFakeObjects(), mode, identity.Mode(s.AgentTokens))...))
	t.Cleanup(srv.Close)
	return &UtenaServer{URL: srv.URL, DatabaseURL: dbURL, DB: db, HTTP: HTTPClient(srv.URL), Work: w, srv: srv}
}

func Controllers(db *database.DB, logger *slog.Logger, wc *work.Client, objects artifact.Objects) []server.Controller {
	return ControllersWith(db, logger, wc, objects, defaultMode())
}

// defaultMode is the server's own default for server.permissions.
func defaultMode() grant.Mode {
	var s config.Server
	s.Defaults()
	return grant.Mode(s.Permissions)
}

// IdentityKey is the key that signs agent tokens in a test server.
var IdentityKey = strings.Repeat("i", 32)

func ControllersWith(db *database.DB, logger *slog.Logger, wc *work.Client, objects artifact.Objects, mode grant.Mode) []server.Controller {
	return ControllersFor(db, logger, wc, objects, mode, identity.Log)
}

// ControllersFor is ControllersWith with the mode of agent tokens.
func ControllersFor(db *database.DB, logger *slog.Logger, wc *work.Client, objects artifact.Objects, mode grant.Mode, tokens identity.Mode) []server.Controller {
	hosts := host.NewService(host.NewStore(db))
	repos := repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db))
	rosters := roster.NewService(roster.NewStore(db), hosts).WithIdentity(identity.NewSigner(IdentityKey))
	grantStore := grant.NewStore(db)
	projects := project.NewService(project.NewStore(db), hosts, repos, wc, grantStore)
	people := person.NewService(person.NewStore(db), func() time.Time { return time.Now().UTC() })
	wc.WithNames(person.NameLookup(people))
	assignments := assignment.NewService(assignment.NewStore(db), hosts, rosters, projects, wc, people, grantStore, grant.NewChecker(grantStore, mode, logger)).WithLogger(logger).WithAgentTokens(tokens)
	artifacts := artifact.NewService(artifact.NewStore(db), objects, assignments, ArtifactMaxSize, grantStore)
	assignments.WithArtifacts(artifacts)
	grants := grant.NewService(grantStore, rosters, func() time.Time { return time.Now().UTC() }).WithProjects(assignments.ProjectsOf)
	return []server.Controller{
		health.NewController(health.NewService(health.Database(db)), logger),
		host.NewController(hosts, logger),
		roster.NewController(rosters, logger),
		repo.NewController(repos, logger),
		project.NewController(projects, assignments.ActorOf, logger),
		assignment.NewController(assignments, logger),
		assignment.NewWorkController(assignments, logger),
		assignment.NewWhoamiController(assignments, logger),
		artifact.NewController(artifacts, logger),
		grant.NewController(grants, assignments.Actor, assignments.GrantCheck, logger),
	}
}

func (r *UtenaServer) Close() { r.srv.Close() }

func (r *UtenaServer) AddRepo(t testing.TB, name, url string) {
	t.Helper()
	require.NoError(t, r.DB.Gorm().Create(&model.Repo{Name: name, URL: url}).Error)
}

func (r *UtenaServer) Rows(t testing.TB) []string {
	t.Helper()
	var rows []string
	require.NoError(t, r.DB.Gorm().Raw("SELECT c.workspace || '/' || p.name FROM checkouts c JOIN repos p ON p.id = c.repo_id").Scan(&rows).Error)
	sort.Strings(rows)
	return rows
}

func (r *UtenaServer) RepoNames(t testing.TB) []string {
	t.Helper()
	var names []string
	require.NoError(t, r.DB.Gorm().Raw("SELECT name FROM repos").Scan(&names).Error)
	sort.Strings(names)
	return names
}
