package testsupport

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/record"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/server"
)

var Token = strings.Repeat("t", 32)

func HTTPClient(url string) *http.Client {
	client, err := api.NewTokenClient(url, Token, nil)
	if err != nil {
		panic(err)
	}
	return client
}

type RecordServer struct {
	URL  string
	DB   *database.DB
	HTTP *http.Client

	srv *httptest.Server
}

func NewRecordServer(t testing.TB) *RecordServer {
	t.Helper()
	return NewRecordServerWith(t, Settings{})
}

func NewRecordServerWith(t testing.TB, s Settings) *RecordServer {
	t.Helper()
	db := NewMigratedDBWith(t, s)
	logger := Logger()
	srv := httptest.NewServer(server.NewHandler(logger, Token, Controllers(db, logger)...))
	t.Cleanup(srv.Close)
	return &RecordServer{URL: srv.URL, DB: db, HTTP: HTTPClient(srv.URL), srv: srv}
}

func Controllers(db *database.DB, logger *slog.Logger) []server.Controller {
	hosts := host.NewService(host.NewStore(db))
	repos := repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db))
	rosters := roster.NewService(roster.NewStore(db), hosts)
	projects := project.NewService(project.NewStore(db), hosts, repos)
	return []server.Controller{
		health.NewController(health.NewService(db), logger),
		host.NewController(hosts, logger),
		roster.NewController(rosters, logger),
		repo.NewController(repos, logger),
		project.NewController(projects, logger),
		assignment.NewController(assignment.NewService(assignment.NewStore(db), hosts, rosters, projects), logger),
	}
}

func (r *RecordServer) Close() { r.srv.Close() }

func (r *RecordServer) AddRepo(t testing.TB, name, url string) {
	t.Helper()
	require.NoError(t, r.DB.Gorm().Create(&record.Repo{Name: name, URL: url}).Error)
}

func (r *RecordServer) Rows(t testing.TB) []string {
	t.Helper()
	var rows []string
	require.NoError(t, r.DB.Gorm().Raw("SELECT c.workspace || '/' || p.name FROM checkouts c JOIN repos p ON p.id = c.repo_id").Scan(&rows).Error)
	sort.Strings(rows)
	return rows
}

func (r *RecordServer) RepoNames(t testing.TB) []string {
	t.Helper()
	var names []string
	require.NoError(t, r.DB.Gorm().Raw("SELECT name FROM repos").Scan(&names).Error)
	sort.Strings(names)
	return names
}
