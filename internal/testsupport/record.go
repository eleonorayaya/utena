package testsupport

import (
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/record"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/server"
)

type RecordServer struct {
	URL string
	DB  *database.DB

	srv *httptest.Server
}

func NewRecordServer(t testing.TB) *RecordServer {
	t.Helper()
	db := NewMigratedDB(t)
	logger := Logger()
	service := repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db))
	hosts := host.NewService(host.NewStore(db))
	srv := httptest.NewServer(server.NewRouter(logger,
		host.NewController(hosts, logger),
		roster.NewController(roster.NewService(roster.NewStore(db), hosts), logger),
		repo.NewController(service, logger),
	))
	t.Cleanup(srv.Close)
	return &RecordServer{URL: srv.URL, DB: db, srv: srv}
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
