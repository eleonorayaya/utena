package database_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func strs(t *testing.T, db *gorm.DB, query string, args ...any) []string {
	t.Helper()
	var out []string
	require.NoError(t, db.Raw(query, args...).Scan(&out).Error)
	sort.Strings(out)
	return out
}

func tablesAmong(t *testing.T, db *database.DB, names ...string) []string {
	t.Helper()
	var out []string
	schema := testsupport.Schema(t, db)
	for _, n := range names {
		if _, ok := schema[n]; ok {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func columnNames(t *testing.T, db *database.DB, table string, among ...string) []string {
	t.Helper()
	var out []string
	for _, c := range testsupport.Schema(t, db)[table].Columns {
		for _, n := range among {
			if c.Name == n {
				out = append(out, n)
			}
		}
	}
	return out
}

var versions = []string{"0001_record", "0002_checkouts", "0003_workspace_agents", "0004_opencode_kind", "0005_projects", "0006_assignments", "0007_assignments_goal", "0008_artifacts", "0009_grants", "0010_people", "0011_agent_session", "0012_comments", "0013_project_prefix", "0014_project_prefix_all", "0015_project_base"}

func TestMigrate_RunningTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	before := testsupport.Schema(t, db)
	versionsBefore := strs(t, db.Gorm(), "SELECT version FROM schema_migrations")

	require.NoError(t, db.Migrate(context.Background(), testsupport.Logger()))

	assert.Equal(t, before, testsupport.Schema(t, db))
	assert.Equal(t, versionsBefore, strs(t, db.Gorm(), "SELECT version FROM schema_migrations"))
	assert.Equal(t, versions, versionsBefore)
}

func TestMigrate_AppliesAreLoggedOnceAndNotAgain(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	first := &captureLog{}
	second := &captureLog{}

	require.NoError(t, db.Migrate(context.Background(), first.logger()))
	require.NoError(t, db.Migrate(context.Background(), second.logger()))

	assert.Equal(t, 1, first.count("migration applied", "version=0001_record"))
	assert.Equal(t, 1, first.count("migration applied", "version=0002_checkouts"))
	assert.Equal(t, 1, first.count("migration applied", "version=0003_workspace_agents"))
	assert.Equal(t, 1, first.count("migration applied", "version=0004_opencode_kind"))
	assert.Equal(t, 1, first.count("migration applied", "version=0005_projects"))
	assert.Equal(t, 1, first.count("migration applied", "version=0006_assignments"))
	assert.Equal(t, 0, second.count("migration applied", ""))
}

func TestMigrate_0003AppliesOnADatabaseStoppedAt0002AndKeepsItsRows(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 2))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', 'c1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a2', 'w1', 'scratch', 'claude', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.Empty(t, columnNames(t, db, "agents", "launch"))

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 3))

	assert.Equal(t, []string{"impl:c1", "scratch:"}, strs(t, g, "SELECT name || ':' || coalesce(conversation_id, '') FROM agents"))
	assert.Equal(t, []string{"{}", "{}"}, strs(t, g, "SELECT CAST(launch AS text) FROM agents"))
	assert.Equal(t, []string{"demo"}, strs(t, g, "SELECT name FROM workspaces"))
	assert.Equal(t, []string{"0001_record", "0002_checkouts", "0003_workspace_agents"}, strs(t, g, "SELECT version FROM schema_migrations"))
}

func TestMigrate_0004DeletesTheCrushRowsAndRejectsCrushAfterwards(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 3))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', 'c1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a2', 'w1', 'scratch', 'crush', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)

	require.NoError(t, db.Migrate(ctx, testsupport.Logger()))

	assert.Equal(t, []string{"impl:claude"}, strs(t, g, "SELECT name || ':' || kind FROM agents"))
	assert.Error(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a3', 'w1', 'again', 'crush', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	assert.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a4', 'w1', 'oc', 'opencode', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	assert.Equal(t, versions, strs(t, g, "SELECT version FROM schema_migrations"))
}

func TestMigrate_0011BackfillsTheSessionOfClaudeAgentsAndKeepsItUnique(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 10))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', 'c1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a2', 'w1', 'old', 'claude', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a3', 'w1', 'oc', 'opencode', 'x', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)

	require.NoError(t, db.Migrate(ctx, testsupport.Logger()))

	assert.Equal(t, []string{"impl:c1", "oc:", "old:"}, strs(t, g, "SELECT name || ':' || session_id FROM agents"))
	assert.Error(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, session_id, created_at, updated_at) VALUES ('a4', 'w1', 'dup', 'claude', 'c1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error, "a session id is held by one agent")
	assert.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a5', 'w1', 'plain', 'claude', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error, "agents with no session do not clash")
}

func TestMigrate_ConstraintsHold(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()

	host := &model.Host{Name: "h1", Endpoint: "e"}
	require.NoError(t, g.Create(host).Error)
	require.NoError(t, g.Create(&model.Repo{Name: "r1", URL: "u"}).Error)
	ws1 := &model.Workspace{Name: "w1", HostID: host.ID}
	ws2 := &model.Workspace{Name: "w2", HostID: host.ID}
	require.NoError(t, g.Create(ws1).Error)
	require.NoError(t, g.Create(ws2).Error)
	require.NoError(t, g.Create(&model.Agent{WorkspaceID: ws1.ID, Name: "a", Kind: "claude"}).Error)

	t.Run("duplicate host name", func(t *testing.T) {
		assert.Error(t, g.Create(&model.Host{Name: "h1", Endpoint: "other"}).Error)
	})
	t.Run("duplicate repo name", func(t *testing.T) {
		assert.Error(t, g.Create(&model.Repo{Name: "r1", URL: "other"}).Error)
	})
	t.Run("duplicate workspace name", func(t *testing.T) {
		assert.Error(t, g.Create(&model.Workspace{Name: "w1", HostID: host.ID}).Error)
	})
	t.Run("duplicate agent name in one workspace", func(t *testing.T) {
		assert.Error(t, g.Create(&model.Agent{WorkspaceID: ws1.ID, Name: "a", Kind: "opencode"}).Error)
	})
	t.Run("same agent name in two workspaces", func(t *testing.T) {
		assert.NoError(t, g.Create(&model.Agent{WorkspaceID: ws2.ID, Name: "a"}).Error)
	})
	t.Run("kind other than claude or opencode", func(t *testing.T) {
		assert.Error(t, g.Create(&model.Agent{WorkspaceID: ws1.ID, Name: "bad", Kind: "gpt"}).Error)
	})
	t.Run("kind defaults to claude", func(t *testing.T) {
		require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, created_at, updated_at) VALUES ('k1', ?, 'dflt', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)", ws1.ID).Error)
		var kind string
		require.NoError(t, g.Raw("SELECT kind FROM agents WHERE id = 'k1'").Scan(&kind).Error)
		assert.Equal(t, "claude", kind)
	})
	t.Run("workspace with an unknown host", func(t *testing.T) {
		assert.Error(t, g.Create(&model.Workspace{Name: "orphan", HostID: "nope"}).Error)
	})
	t.Run("rows omitting required columns", func(t *testing.T) {
		for _, q := range []string{
			"INSERT INTO hosts (id, endpoint, created_at, updated_at) VALUES ('x1', 'e', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
			"INSERT INTO hosts (id, name, created_at, updated_at) VALUES ('x2', 'n', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
			"INSERT INTO hosts (id, name, endpoint) VALUES ('x3', 'n3', 'e')",
			"INSERT INTO repos (id, name, created_at, updated_at) VALUES ('x4', 'n4', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		} {
			assert.Error(t, g.Exec(q).Error, q)
		}
	})
	t.Run("deleting a host that has a workspace", func(t *testing.T) {
		assert.Error(t, g.Exec("DELETE FROM hosts WHERE id = ?", host.ID).Error)
		var n int64
		require.NoError(t, g.Raw("SELECT count(*) FROM hosts").Scan(&n).Error)
		assert.EqualValues(t, 1, n)
	})
	t.Run("deleting a workspace deletes its agents", func(t *testing.T) {
		require.NoError(t, g.Exec("DELETE FROM workspaces WHERE id = ?", ws1.ID).Error)
		var n int64
		require.NoError(t, g.Raw("SELECT count(*) FROM agents WHERE workspace_id = ?", ws1.ID).Scan(&n).Error)
		assert.EqualValues(t, 0, n)
		require.NoError(t, g.Raw("SELECT count(*) FROM agents WHERE workspace_id = ?", ws2.ID).Scan(&n).Error)
		assert.EqualValues(t, 1, n)
	})
}

func TestMigrate_ARowWithoutAnIDIsRejectedOnPostgresOnlyAndIDsComeFromTheModels(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	insert := "INSERT INTO hosts (name, endpoint, created_at, updated_at) VALUES ('n2', 'e', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)"

	testsupport.OnDialect(t, db, testsupport.Arms{
		Postgres: func(t testing.TB) { assert.Error(t, g.Exec(insert).Error) },
		SQLite:   func(t testing.TB) { assert.NoError(t, g.Exec(insert).Error) },
	})
	host := &model.Host{Name: "h1", Endpoint: "e"}
	require.NoError(t, g.Create(host).Error)
	assert.Len(t, host.ID, 32)
}

func TestMigrate_CheckoutsConstraintsHold(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	r1 := &model.Repo{Name: "r1", URL: "u1"}
	r2 := &model.Repo{Name: "r2", URL: "u2"}
	require.NoError(t, g.Create(r1).Error)
	require.NoError(t, g.Create(r2).Error)
	require.NoError(t, g.Create(&model.Checkout{Workspace: "w1", RepoID: r1.ID}).Error)

	t.Run("deleting a repo that has a checkout is rejected", func(t *testing.T) {
		err := g.Exec("DELETE FROM repos WHERE id = ?", r1.ID).Error
		require.Error(t, err)
		assert.True(t, database.IsRestrictViolation(g.Exec("DELETE FROM repos WHERE id = ?", r1.ID).Error), err.Error())
		var n int64
		require.NoError(t, g.Raw("SELECT count(*) FROM repos WHERE id = ?", r1.ID).Scan(&n).Error)
		assert.EqualValues(t, 1, n)
	})
	t.Run("the same workspace and repo twice is rejected", func(t *testing.T) {
		err := g.Create(&model.Checkout{Workspace: "w1", RepoID: r1.ID}).Error
		assert.True(t, database.IsDuplicate(err), "%v", err)
	})
	t.Run("the same workspace with another repo, and another workspace with the same repo, are fine", func(t *testing.T) {
		assert.NoError(t, g.Create(&model.Checkout{Workspace: "w1", RepoID: r2.ID}).Error)
		assert.NoError(t, g.Create(&model.Checkout{Workspace: "w2", RepoID: r1.ID}).Error)
	})
	t.Run("a checkout of an unknown repo is rejected", func(t *testing.T) {
		err := g.Create(&model.Checkout{Workspace: "w3", RepoID: "nope"}).Error
		assert.True(t, database.IsRestrictViolation(err), "%v", err)
	})
	t.Run("rows omitting required columns", func(t *testing.T) {
		for _, q := range []string{
			"INSERT INTO checkouts (id, repo_id, created_at, updated_at) VALUES ('x1', 'nope', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
			"INSERT INTO checkouts (id, workspace, created_at, updated_at) VALUES ('x2', 'w', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		} {
			assert.Error(t, g.Exec(q).Error, q)
		}
	})
	t.Run("the unique index has its name and the foreign key restricts", func(t *testing.T) {
		schema := testsupport.Schema(t, db)
		assert.Contains(t, schema["checkouts"].Indexes, testsupport.Index{Name: "checkouts_workspace_repo_id_idx", Unique: true, Columns: []string{"workspace", "repo_id"}})
		assert.Equal(t, []testsupport.ForeignKey{{Columns: []string{"repo_id"}, Target: "repos(id)", OnDelete: "restrict"}}, schema["checkouts"].ForeignKeys)
	})
}

func TestMigrate_ModelsMatchTheTables(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	conv := "c1"

	host := &model.Host{Name: "h", Endpoint: "e"}
	require.NoError(t, g.Create(host).Error)
	ws := &model.Workspace{Name: "w", HostID: host.ID}
	require.NoError(t, g.Create(ws).Error)
	agent := &model.Agent{WorkspaceID: ws.ID, Name: "a", ConversationID: &conv}
	require.NoError(t, g.Create(agent).Error)

	var got model.Agent
	require.NoError(t, g.First(&got, "id = ?", agent.ID).Error)
	assert.Len(t, got.ID, 32)
	assert.Equal(t, "claude", got.Kind)
	assert.Equal(t, &conv, got.ConversationID)
	assert.False(t, got.CreatedAt.IsZero())
	assert.False(t, got.UpdatedAt.IsZero())
}

func TestDB_PingFailsWhenNothingAnswers(t *testing.T) {
	t.Parallel()
	var open func() (*database.DB, error)
	testsupport.OnDialect(t, testsupport.NewDB(t), testsupport.Arms{
		Postgres: func(t testing.TB) {
			addr := testsupport.HangingListener(t)
			open = func() (*database.DB, error) {
				return database.NewPostgres(fmt.Sprintf("postgres://u:p@%s/d", addr), 300*time.Millisecond, 4, testsupport.Logger())
			}
		},
		SQLite: func(t testing.TB) {
			path := filepath.Join(t.TempDir(), "missing", "record.db")
			open = func() (*database.DB, error) {
				return database.NewSQLite(path, 300*time.Millisecond, 4, testsupport.Logger())
			}
		},
	})

	start := time.Now()
	db, err := open()
	if err == nil {
		t.Cleanup(func() { _ = db.Close() })
		err = db.Ping(context.Background())
	}

	require.Error(t, err)
	assert.Less(t, time.Since(start), 3*time.Second)
}

func TestMigrate_0005CreatesTheProjectTablesFrom0004(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 4))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.Empty(t, tablesAmong(t, db, "projects", "project_repos"))

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 5))

	assert.Equal(t, []string{"project_repos", "projects"}, tablesAmong(t, db, "projects", "project_repos"))
	schema := testsupport.Schema(t, db)
	assert.Equal(t, []testsupport.Index{{Name: "project_repos_pkey", Unique: true, Columns: []string{"id"}}, {Name: "project_repos_project_id_repo_id_idx", Unique: true, Columns: []string{"project_id", "repo_id"}}}, schema["project_repos"].Indexes)
	assert.Equal(t, []testsupport.Index{{Name: "projects_host_id_name_idx", Unique: true, Columns: []string{"host_id", "name"}}, {Name: "projects_pkey", Unique: true, Columns: []string{"id"}}}, schema["projects"].Indexes)
	assert.Equal(t, []testsupport.ForeignKey{{Columns: []string{"project_id"}, Target: "projects(id)", OnDelete: "cascade"}, {Columns: []string{"repo_id"}, Target: "repos(id)", OnDelete: "restrict"}}, schema["project_repos"].ForeignKeys)
	assert.Equal(t, []testsupport.ForeignKey{{Columns: []string{"host_id"}, Target: "hosts(id)", OnDelete: "restrict"}}, schema["projects"].ForeignKeys)
	assert.Equal(t, []string{"box"}, strs(t, g, "SELECT name FROM hosts"))
}

func TestMigrate_ProjectsAreUniquePerHostAndTheirLinksPerRepo(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'a', 'x', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), ('h2', 'b', 'x', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO repos (id, name, url, created_at, updated_at) VALUES ('r1', 'api', '/r', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES ('p1', 'alpha', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), ('p2', 'alpha', 'h2', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO project_repos (id, project_id, repo_id, created_at, updated_at) VALUES ('l1', 'p1', 'r1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)

	err := g.Exec("INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES ('p3', 'alpha', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error
	assert.True(t, database.IsDuplicate(err), "%v", err)
	err = g.Exec("INSERT INTO project_repos (id, project_id, repo_id, created_at, updated_at) VALUES ('l2', 'p1', 'r1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error
	assert.True(t, database.IsDuplicate(err), "%v", err)

	require.NoError(t, g.Exec("DELETE FROM projects WHERE id = 'p1'").Error)
	assert.Empty(t, strs(t, g, "SELECT id FROM project_repos"), "deleting a project removes its links")
	require.NoError(t, g.Exec("INSERT INTO project_repos (id, project_id, repo_id, created_at, updated_at) VALUES ('l3', 'p2', 'r1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	assert.True(t, database.IsRestrictViolation(g.Exec("DELETE FROM repos WHERE id = 'r1'").Error))
	assert.True(t, database.IsRestrictViolation(g.Exec("DELETE FROM hosts WHERE id = 'h2'").Error))
}

func TestMigrate_0006AppliesOnADatabaseStoppedAt0005AndKeepsItsRows(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 5))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', 'c1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	require.Empty(t, tablesAmong(t, db, "agent_tags", "assignments"))

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 6))

	assert.Equal(t, []string{"agent_tags", "assignments"}, tablesAmong(t, db, "agent_tags", "assignments"))
	assert.Equal(t, []string{"impl:c1"}, strs(t, g, "SELECT name || ':' || conversation_id FROM agents"))
	assert.Equal(t, versions[:6], strs(t, g, "SELECT version FROM schema_migrations"))
}

func TestMigrate_0006HasTheTwoNamedUniqueIndexes(t *testing.T) {
	t.Parallel()
	schema := testsupport.Schema(t, testsupport.NewMigratedDB(t))

	assert.Contains(t, schema["agent_tags"].Indexes, testsupport.Index{Name: "agent_tags_agent_id_tag_idx", Unique: true, Columns: []string{"agent_id", "tag"}})
	assert.Contains(t, schema["assignments"].Indexes, testsupport.Index{Name: "assignments_host_id_goal_idx", Unique: true, Columns: []string{"host_id", "goal"}})
}

func TestMigrate_0007RenamesTheAssignmentColumnAndKeepsItsRows(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 6))
	for _, stmt := range []string{
		"INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'e', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES ('p1', 'alpha', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO assignments (id, host_id, workspace_id, project_id, piece, created_at, updated_at) VALUES ('s1', 'h1', 'w1', 'p1', 'ut-1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
	} {
		require.NoError(t, g.Exec(stmt).Error, stmt)
	}

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 7))

	assert.Equal(t, []string{"ut-1"}, strs(t, g, "SELECT goal FROM assignments"))
	assert.Error(t, g.Exec("INSERT INTO assignments (id, host_id, workspace_id, project_id, goal, created_at, updated_at) VALUES ('s2', 'h1', 'w1', 'p1', 'ut-1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
}

func TestMigrate_0006References(t *testing.T) {
	t.Parallel()
	schema := testsupport.Schema(t, testsupport.NewMigratedDB(t))

	assert.Equal(t, []testsupport.ForeignKey{{Columns: []string{"agent_id"}, Target: "agents(id)", OnDelete: "cascade"}}, schema["agent_tags"].ForeignKeys)
	assert.Equal(t, []testsupport.ForeignKey{
		{Columns: []string{"host_id"}, Target: "hosts(id)", OnDelete: "restrict"},
		{Columns: []string{"project_id"}, Target: "projects(id)", OnDelete: "restrict"},
		{Columns: []string{"workspace_id"}, Target: "workspaces(id)", OnDelete: "restrict"},
	}, schema["assignments"].ForeignKeys)
}

func TestMigrate_0006DeletingAnAgentRemovesItsTagsAndAnAssignmentBlocksItsWorkspaceAndProject(t *testing.T) {
	t.Parallel()
	g := testsupport.NewMigratedDB(t).Gorm()
	for _, stmt := range []string{
		"INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'e', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES ('p1', 'alpha', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO agent_tags (id, agent_id, tag, created_at, updated_at) VALUES ('t1', 'a1', 'role:impl', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO assignments (id, host_id, workspace_id, project_id, goal, created_at, updated_at) VALUES ('s1', 'h1', 'w1', 'p1', 'ut-1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
	} {
		require.NoError(t, g.Exec(stmt).Error, stmt)
	}

	assert.Error(t, g.Exec("INSERT INTO agent_tags (id, agent_id, tag, created_at, updated_at) VALUES ('t2', 'a1', 'role:impl', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	assert.Error(t, g.Exec("INSERT INTO assignments (id, host_id, workspace_id, project_id, goal, created_at, updated_at) VALUES ('s2', 'h1', 'w1', 'p1', 'ut-1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	assert.Error(t, g.Exec("DELETE FROM workspaces WHERE id = 'w1'").Error)
	assert.Error(t, g.Exec("DELETE FROM projects WHERE id = 'p1'").Error)
	require.NoError(t, g.Exec("DELETE FROM agents WHERE id = 'a1'").Error)
	assert.Empty(t, strs(t, g, "SELECT tag FROM agent_tags"))
	require.NoError(t, g.Exec("DELETE FROM assignments WHERE id = 's1'").Error)
	assert.NoError(t, g.Exec("DELETE FROM workspaces WHERE id = 'w1'").Error)
	assert.NoError(t, g.Exec("DELETE FROM projects WHERE id = 'p1'").Error)
}

func testSQLitePath(t *testing.T) string { return filepath.Join(t.TempDir(), "record.db") }

func jsonBody(s string) *strings.Reader { return strings.NewReader(s) }

func TestMigrate_0010CreatesPeopleWithAUniqueNameAndASubjectIndex(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()

	table := testsupport.Schema(t, db)["people"]
	notNull := map[string]bool{}
	for _, c := range table.Columns {
		notNull[c.Name] = c.NotNull
	}
	assert.Equal(t, map[string]bool{"id": true, "name": true, "subject": true, "first_seen": true, "last_seen": true}, notNull)
	indexes := map[string]bool{}
	for _, i := range table.Indexes {
		if i.Name == "people_name_idx" || i.Name == "people_subject_idx" {
			indexes[i.Name] = i.Unique
		}
	}
	assert.Equal(t, map[string]bool{"people_name_idx": true, "people_subject_idx": false}, indexes)

	insert := func(id, name string) error {
		return g.Exec("INSERT INTO people (id, name, first_seen, last_seen) VALUES (?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)", id, name).Error
	}
	require.NoError(t, insert("p1", "ann"))
	assert.Error(t, insert("p2", "ann"), "a name is unique")
	assert.NoError(t, insert("p3", "bob"))
	assert.Equal(t, []string{""}, strs(t, g, "SELECT DISTINCT subject FROM people"), "the subject defaults to empty")
}

func TestMigrate_0009CreatesGrantsWithTheirIndexesAndTheCascade(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()

	table := testsupport.Schema(t, db)["grants"]
	var columns []string
	for _, c := range table.Columns {
		columns = append(columns, c.Name)
	}
	assert.ElementsMatch(t, []string{"id", "principal", "resource", "scope", "action", "granted_by", "parent", "source", "created_at"}, columns)
	notNull := map[string]bool{}
	for _, c := range table.Columns {
		notNull[c.Name] = c.NotNull
	}
	assert.Equal(t, map[string]bool{"id": true, "principal": true, "resource": true, "scope": true, "action": true, "granted_by": false, "parent": false, "source": true, "created_at": true}, notNull)
	indexes := map[string]bool{}
	for _, i := range table.Indexes {
		if i.Name == "grants_principal_idx" || i.Name == "grants_parent_idx" || i.Name == "grants_root_idx" {
			indexes[i.Name] = i.Unique
		}
	}
	assert.Equal(t, map[string]bool{"grants_principal_idx": false, "grants_parent_idx": false, "grants_root_idx": true}, indexes)
	assert.Equal(t, []testsupport.ForeignKey{{Columns: []string{"parent"}, Target: "grants(id)", OnDelete: "cascade"}}, table.ForeignKeys)

	insert := func(id, principal, resource, source string, parent any) error {
		return g.Exec("INSERT INTO grants (id, principal, resource, scope, action, parent, source, created_at) VALUES (?, ?, ?, 'all', 'create', ?, ?, CURRENT_TIMESTAMP)", id, principal, resource, parent, source).Error
	}
	require.NoError(t, insert("g1", "person:ann", "hosts", "person", nil))
	assert.Error(t, insert("g2", "person:ann", "hosts", "person", nil), "a root grant is unique")
	assert.NoError(t, insert("g3", "person:bob", "hosts", "person", nil))
	assert.Error(t, insert("g4", "person:ann", "pets", "person", nil), "the resource is one of the seven")
	assert.Error(t, insert("g5", "person:ann", "repos", "owner", nil), "the source is one of the three")
	require.NoError(t, insert("c1", "person:ann", "hosts", "delegation", "g1"), "a copy may repeat its parent's triple")
	require.NoError(t, insert("c2", "person:ann", "hosts", "delegation", "g1"))
	assert.Equal(t, []string{"c1", "c2", "g1", "g3"}, strs(t, g, "SELECT id FROM grants ORDER BY id"))

	require.NoError(t, g.Exec("DELETE FROM grants WHERE id = 'g1'").Error)

	assert.Equal(t, []string{"g3"}, strs(t, g, "SELECT id FROM grants ORDER BY id"), "the copies go with their parent")
}
