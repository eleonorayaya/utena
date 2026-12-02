package database_test

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/record"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func strs(t *testing.T, db *gorm.DB, query string, args ...any) []string {
	t.Helper()
	var out []string
	require.NoError(t, db.Raw(query, args...).Scan(&out).Error)
	sort.Strings(out)
	return out
}

func TestMigrate_CreatesExactlyTheRecordTables(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)

	tables := strs(t, db.Gorm(), "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public'")

	assert.Equal(t, []string{"agent_tags", "agents", "assignments", "checkouts", "hosts", "project_repos", "projects", "repos", "schema_migrations", "workspaces"}, tables)
}

func TestMigrate_TablesHaveExactlyTheSpecifiedColumns(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)

	want := map[string][]string{
		"hosts":             {"created_at", "endpoint", "id", "name", "updated_at"},
		"repos":             {"created_at", "id", "name", "updated_at", "url"},
		"workspaces":        {"created_at", "host_id", "id", "name", "updated_at"},
		"agents":            {"conversation_id", "created_at", "id", "kind", "launch", "name", "updated_at", "workspace_id"},
		"checkouts":         {"created_at", "id", "repo_id", "updated_at", "workspace"},
		"projects":          {"created_at", "host_id", "id", "name", "updated_at"},
		"project_repos":     {"created_at", "id", "project_id", "repo_id", "updated_at"},
		"agent_tags":        {"agent_id", "created_at", "id", "tag", "updated_at"},
		"assignments":       {"created_at", "host_id", "id", "piece", "project_id", "updated_at", "workspace_id"},
		"schema_migrations": {"applied_at", "version"},
	}
	for table, columns := range want {
		got := strs(t, db.Gorm(), "SELECT column_name FROM information_schema.columns WHERE table_schema = 'public' AND table_name = ?", table)
		assert.Equal(t, columns, got, table)
	}
	nullable := strs(t, db.Gorm(), "SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'public' AND is_nullable = 'YES'")
	assert.Equal(t, []string{"agents.conversation_id"}, nullable)
}

func schemaSnapshot(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var out []string
	out = append(out, strs(t, db, "SELECT table_name || '.' || column_name || ':' || data_type || ':' || is_nullable || ':' || coalesce(column_default, '') FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'schema_migrations'")...)
	out = append(out, strs(t, db, "SELECT indexdef FROM pg_indexes WHERE schemaname = 'public'")...)
	out = append(out, strs(t, db, "SELECT conrelid::regclass || ':' || conname || ':' || pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace = 'public'::regnamespace")...)
	return out
}

func TestMigrate_RunningTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	before := schemaSnapshot(t, db.Gorm())
	versionsBefore := strs(t, db.Gorm(), "SELECT version FROM schema_migrations")

	require.NoError(t, db.Migrate(context.Background(), testsupport.Logger()))

	assert.Equal(t, before, schemaSnapshot(t, db.Gorm()))
	assert.Equal(t, versionsBefore, strs(t, db.Gorm(), "SELECT version FROM schema_migrations"))
	assert.Equal(t, []string{"0001_record", "0002_checkouts", "0003_workspace_agents", "0004_opencode_kind", "0005_projects", "0006_assignments"}, versionsBefore)
}

func TestMigrate_AppliesAreLoggedOnceAndNotAgain(t *testing.T) {
	t.Parallel()
	db, err := database.New(testsupport.NewDatabaseURL(t), 5*time.Second, testsupport.Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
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
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', 'c1', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a2', 'w1', 'scratch', 'claude', now(), now())").Error)
	require.Empty(t, strs(t, g, "SELECT column_name FROM information_schema.columns WHERE table_name = 'agents' AND column_name = 'launch'"))

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 3))

	assert.Equal(t, []string{"impl:c1", "scratch:"}, strs(t, g, "SELECT name || ':' || coalesce(conversation_id, '') FROM agents"))
	assert.Equal(t, []string{"{}", "{}"}, strs(t, g, "SELECT launch::text FROM agents"))
	assert.Equal(t, []string{"demo"}, strs(t, g, "SELECT name FROM workspaces"))
	assert.Equal(t, []string{"0001_record", "0002_checkouts", "0003_workspace_agents"}, strs(t, g, "SELECT version FROM schema_migrations"))
}

func TestMigrate_0004DeletesTheCrushRowsAndRejectsCrushAfterwards(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 3))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', 'c1', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a2', 'w1', 'scratch', 'crush', now(), now())").Error)

	require.NoError(t, db.Migrate(ctx, testsupport.Logger()))

	assert.Equal(t, []string{"impl:claude"}, strs(t, g, "SELECT name || ':' || kind FROM agents"))
	assert.Error(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a3', 'w1', 'again', 'crush', now(), now())").Error)
	assert.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a4', 'w1', 'oc', 'opencode', now(), now())").Error)
	assert.Equal(t, []string{"0001_record", "0002_checkouts", "0003_workspace_agents", "0004_opencode_kind", "0005_projects", "0006_assignments"}, strs(t, g, "SELECT version FROM schema_migrations"))
}

func TestMigrate_ConstraintsHold(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()

	host := &record.Host{Name: "h1", Endpoint: "e"}
	require.NoError(t, g.Create(host).Error)
	require.NoError(t, g.Create(&record.Repo{Name: "r1", URL: "u"}).Error)
	ws1 := &record.Workspace{Name: "w1", HostID: host.ID}
	ws2 := &record.Workspace{Name: "w2", HostID: host.ID}
	require.NoError(t, g.Create(ws1).Error)
	require.NoError(t, g.Create(ws2).Error)
	require.NoError(t, g.Create(&record.Agent{WorkspaceID: ws1.ID, Name: "a", Kind: "claude"}).Error)

	t.Run("duplicate host name", func(t *testing.T) {
		assert.Error(t, g.Create(&record.Host{Name: "h1", Endpoint: "other"}).Error)
	})
	t.Run("duplicate repo name", func(t *testing.T) {
		assert.Error(t, g.Create(&record.Repo{Name: "r1", URL: "other"}).Error)
	})
	t.Run("duplicate workspace name", func(t *testing.T) {
		assert.Error(t, g.Create(&record.Workspace{Name: "w1", HostID: host.ID}).Error)
	})
	t.Run("duplicate agent name in one workspace", func(t *testing.T) {
		assert.Error(t, g.Create(&record.Agent{WorkspaceID: ws1.ID, Name: "a", Kind: "opencode"}).Error)
	})
	t.Run("same agent name in two workspaces", func(t *testing.T) {
		assert.NoError(t, g.Create(&record.Agent{WorkspaceID: ws2.ID, Name: "a"}).Error)
	})
	t.Run("kind other than claude or opencode", func(t *testing.T) {
		assert.Error(t, g.Create(&record.Agent{WorkspaceID: ws1.ID, Name: "bad", Kind: "gpt"}).Error)
	})
	t.Run("kind defaults to claude", func(t *testing.T) {
		require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, created_at, updated_at) VALUES ('k1', ?, 'dflt', now(), now())", ws1.ID).Error)
		var kind string
		require.NoError(t, g.Raw("SELECT kind FROM agents WHERE id = 'k1'").Scan(&kind).Error)
		assert.Equal(t, "claude", kind)
	})
	t.Run("workspace with an unknown host", func(t *testing.T) {
		assert.Error(t, g.Create(&record.Workspace{Name: "orphan", HostID: "nope"}).Error)
	})
	t.Run("rows omitting required columns", func(t *testing.T) {
		for _, q := range []string{
			"INSERT INTO hosts (id, endpoint, created_at, updated_at) VALUES ('x1', 'e', now(), now())",
			"INSERT INTO hosts (id, name, created_at, updated_at) VALUES ('x2', 'n', now(), now())",
			"INSERT INTO hosts (name, endpoint, created_at, updated_at) VALUES ('n2', 'e', now(), now())",
			"INSERT INTO hosts (id, name, endpoint) VALUES ('x3', 'n3', 'e')",
			"INSERT INTO repos (id, name, created_at, updated_at) VALUES ('x4', 'n4', now(), now())",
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

func TestMigrate_CheckoutsConstraintsHold(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	r1 := &record.Repo{Name: "r1", URL: "u1"}
	r2 := &record.Repo{Name: "r2", URL: "u2"}
	require.NoError(t, g.Create(r1).Error)
	require.NoError(t, g.Create(r2).Error)
	require.NoError(t, g.Create(&record.Checkout{Workspace: "w1", RepoID: r1.ID}).Error)

	t.Run("deleting a repo that has a checkout is rejected", func(t *testing.T) {
		err := g.Exec("DELETE FROM repos WHERE id = ?", r1.ID).Error
		require.Error(t, err)
		assert.True(t, database.IsRestrictViolation(g.Exec("DELETE FROM repos WHERE id = ?", r1.ID).Error), err.Error())
		var n int64
		require.NoError(t, g.Raw("SELECT count(*) FROM repos WHERE id = ?", r1.ID).Scan(&n).Error)
		assert.EqualValues(t, 1, n)
	})
	t.Run("the same workspace and repo twice is rejected", func(t *testing.T) {
		err := g.Create(&record.Checkout{Workspace: "w1", RepoID: r1.ID}).Error
		assert.True(t, database.IsDuplicate(err), "%v", err)
	})
	t.Run("the same workspace with another repo, and another workspace with the same repo, are fine", func(t *testing.T) {
		assert.NoError(t, g.Create(&record.Checkout{Workspace: "w1", RepoID: r2.ID}).Error)
		assert.NoError(t, g.Create(&record.Checkout{Workspace: "w2", RepoID: r1.ID}).Error)
	})
	t.Run("a checkout of an unknown repo is rejected", func(t *testing.T) {
		err := g.Create(&record.Checkout{Workspace: "w3", RepoID: "nope"}).Error
		assert.True(t, database.IsRestrictViolation(err), "%v", err)
	})
	t.Run("rows omitting required columns", func(t *testing.T) {
		for _, q := range []string{
			"INSERT INTO checkouts (id, repo_id, created_at, updated_at) VALUES ('x1', 'nope', now(), now())",
			"INSERT INTO checkouts (id, workspace, created_at, updated_at) VALUES ('x2', 'w', now(), now())",
		} {
			assert.Error(t, g.Exec(q).Error, q)
		}
	})
	t.Run("the unique index has its name and the foreign key restricts", func(t *testing.T) {
		idx := strs(t, g, "SELECT indexname FROM pg_indexes WHERE schemaname = 'public' AND tablename = 'checkouts'")
		assert.Contains(t, idx, "checkouts_workspace_repo_id_idx")
		def := strs(t, g, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'checkouts'::regclass AND contype = 'f'")
		require.Len(t, def, 1)
		assert.Contains(t, def[0], "ON DELETE RESTRICT")
	})
}

func TestMigrate_ModelsMatchTheTables(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	conv := "c1"

	host := &record.Host{Name: "h", Endpoint: "e"}
	require.NoError(t, g.Create(host).Error)
	ws := &record.Workspace{Name: "w", HostID: host.ID}
	require.NoError(t, g.Create(ws).Error)
	agent := &record.Agent{WorkspaceID: ws.ID, Name: "a", ConversationID: &conv}
	require.NoError(t, g.Create(agent).Error)

	var got record.Agent
	require.NoError(t, g.First(&got, "id = ?", agent.ID).Error)
	assert.Len(t, got.ID, 32)
	assert.Equal(t, "claude", got.Kind)
	assert.Equal(t, &conv, got.ConversationID)
	assert.False(t, got.CreatedAt.IsZero())
	assert.False(t, got.UpdatedAt.IsZero())
}

func TestDB_PingFailsWhenNothingAnswers(t *testing.T) {
	t.Parallel()
	db, err := database.New(fmt.Sprintf("postgres://u:p@%s/d", testsupport.HangingListener(t)), 300*time.Millisecond, testsupport.Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	start := time.Now()
	err = db.Ping(context.Background())

	require.Error(t, err)
	assert.Less(t, time.Since(start), 3*time.Second)
}

func TestMigrate_0005CreatesTheProjectTablesFrom0004(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 4))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', now(), now())").Error)
	require.Empty(t, strs(t, g, "SELECT table_name FROM information_schema.tables WHERE table_name IN ('projects', 'project_repos')"))

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 5))

	assert.Equal(t, []string{"project_repos", "projects"}, strs(t, g, "SELECT table_name FROM information_schema.tables WHERE table_name IN ('projects', 'project_repos')"))
	assert.Equal(t, []string{"project_repos_project_id_repo_id_idx", "projects_host_id_name_idx"}, strs(t, g, "SELECT indexname FROM pg_indexes WHERE indexname IN ('projects_host_id_name_idx', 'project_repos_project_id_repo_id_idx')"))
	assert.Equal(t, []string{"project_repos_project_id_fkey:c", "project_repos_repo_id_fkey:r", "projects_host_id_fkey:r"}, strs(t, g, "SELECT conname || ':' || confdeltype::text FROM pg_constraint WHERE contype = 'f' AND conrelid IN ('projects'::regclass, 'project_repos'::regclass)"))
	assert.Equal(t, []string{"box"}, strs(t, g, "SELECT name FROM hosts"))
}

func TestMigrate_ProjectsAreUniquePerHostAndTheirLinksPerRepo(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'a', 'x', now(), now()), ('h2', 'b', 'x', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO repos (id, name, url, created_at, updated_at) VALUES ('r1', 'api', '/r', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES ('p1', 'asumi', 'h1', now(), now()), ('p2', 'asumi', 'h2', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO project_repos (id, project_id, repo_id, created_at, updated_at) VALUES ('l1', 'p1', 'r1', now(), now())").Error)

	err := g.Exec("INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES ('p3', 'asumi', 'h1', now(), now())").Error
	assert.True(t, database.IsDuplicate(err), "%v", err)
	err = g.Exec("INSERT INTO project_repos (id, project_id, repo_id, created_at, updated_at) VALUES ('l2', 'p1', 'r1', now(), now())").Error
	assert.True(t, database.IsDuplicate(err), "%v", err)

	require.NoError(t, g.Exec("DELETE FROM projects WHERE id = 'p1'").Error)
	assert.Empty(t, strs(t, g, "SELECT id FROM project_repos"), "deleting a project removes its links")
	require.NoError(t, g.Exec("INSERT INTO project_repos (id, project_id, repo_id, created_at, updated_at) VALUES ('l3', 'p2', 'r1', now(), now())").Error)
	assert.True(t, database.IsRestrictViolation(g.Exec("DELETE FROM repos WHERE id = 'r1'").Error))
	assert.True(t, database.IsRestrictViolation(g.Exec("DELETE FROM hosts WHERE id = 'h2'").Error))
}

func TestMigrate_0006AppliesOnADatabaseStoppedAt0005AndKeepsItsRows(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 5))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', now(), now())").Error)
	require.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, conversation_id, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', 'c1', now(), now())").Error)
	require.Empty(t, strs(t, g, "SELECT table_name FROM information_schema.tables WHERE table_name IN ('agent_tags', 'assignments')"))

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 6))

	assert.Equal(t, []string{"agent_tags", "assignments"}, strs(t, g, "SELECT table_name FROM information_schema.tables WHERE table_name IN ('agent_tags', 'assignments')"))
	assert.Equal(t, []string{"impl:c1"}, strs(t, g, "SELECT name || ':' || conversation_id FROM agents"))
	assert.Equal(t, []string{"0001_record", "0002_checkouts", "0003_workspace_agents", "0004_opencode_kind", "0005_projects", "0006_assignments"}, strs(t, g, "SELECT version FROM schema_migrations"))
}

func TestMigrate_0006HasTheTwoNamedUniqueIndexes(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)

	defs := strs(t, db.Gorm(), "SELECT indexname || ':' || indexdef FROM pg_indexes WHERE schemaname = 'public' AND indexname IN ('agent_tags_agent_id_tag_idx', 'assignments_host_id_piece_idx')")

	assert.Equal(t, []string{
		"agent_tags_agent_id_tag_idx:CREATE UNIQUE INDEX agent_tags_agent_id_tag_idx ON public.agent_tags USING btree (agent_id, tag)",
		"assignments_host_id_piece_idx:CREATE UNIQUE INDEX assignments_host_id_piece_idx ON public.assignments USING btree (host_id, piece)",
	}, defs)
}

func TestMigrate_0006References(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)

	refs := strs(t, db.Gorm(), "SELECT conrelid::regclass || ' -> ' || confrelid::regclass || ' ' || confdeltype::text FROM pg_constraint WHERE contype = 'f' AND conrelid::regclass::text IN ('agent_tags', 'assignments')")

	assert.Equal(t, []string{
		"agent_tags -> agents c",
		"assignments -> hosts r",
		"assignments -> projects r",
		"assignments -> workspaces r",
	}, refs)
}

func TestMigrate_0006DeletingAnAgentRemovesItsTagsAndAnAssignmentBlocksItsWorkspaceAndProject(t *testing.T) {
	t.Parallel()
	g := testsupport.NewMigratedDB(t).Gorm()
	for _, stmt := range []string{
		"INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'e', now(), now())",
		"INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', now(), now())",
		"INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES ('p1', 'asumi', 'h1', now(), now())",
		"INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', now(), now())",
		"INSERT INTO agent_tags (id, agent_id, tag, created_at, updated_at) VALUES ('t1', 'a1', 'role:impl', now(), now())",
		"INSERT INTO assignments (id, host_id, workspace_id, project_id, piece, created_at, updated_at) VALUES ('s1', 'h1', 'w1', 'p1', 'ut-1', now(), now())",
	} {
		require.NoError(t, g.Exec(stmt).Error, stmt)
	}

	assert.Error(t, g.Exec("INSERT INTO agent_tags (id, agent_id, tag, created_at, updated_at) VALUES ('t2', 'a1', 'role:impl', now(), now())").Error)
	assert.Error(t, g.Exec("INSERT INTO assignments (id, host_id, workspace_id, project_id, piece, created_at, updated_at) VALUES ('s2', 'h1', 'w1', 'p1', 'ut-1', now(), now())").Error)
	assert.Error(t, g.Exec("DELETE FROM workspaces WHERE id = 'w1'").Error)
	assert.Error(t, g.Exec("DELETE FROM projects WHERE id = 'p1'").Error)
	require.NoError(t, g.Exec("DELETE FROM agents WHERE id = 'a1'").Error)
	assert.Empty(t, strs(t, g, "SELECT tag FROM agent_tags"))
	require.NoError(t, g.Exec("DELETE FROM assignments WHERE id = 's1'").Error)
	assert.NoError(t, g.Exec("DELETE FROM workspaces WHERE id = 'w1'").Error)
	assert.NoError(t, g.Exec("DELETE FROM projects WHERE id = 'p1'").Error)
}
