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

	assert.Equal(t, []string{"agents", "hosts", "repos", "schema_migrations", "workspaces"}, tables)
}

func TestMigrate_TablesHaveExactlyTheSpecifiedColumns(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)

	want := map[string][]string{
		"hosts":             {"created_at", "endpoint", "id", "name", "updated_at"},
		"repos":             {"created_at", "id", "name", "updated_at", "url"},
		"workspaces":        {"created_at", "host_id", "id", "name", "updated_at"},
		"agents":            {"conversation_id", "created_at", "id", "kind", "name", "updated_at", "workspace_id"},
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
	assert.Equal(t, []string{"0001_record"}, versionsBefore)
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
	assert.Equal(t, 0, second.count("migration applied", ""))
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
		assert.Error(t, g.Create(&record.Agent{WorkspaceID: ws1.ID, Name: "a", Kind: "crush"}).Error)
	})
	t.Run("same agent name in two workspaces", func(t *testing.T) {
		assert.NoError(t, g.Create(&record.Agent{WorkspaceID: ws2.ID, Name: "a"}).Error)
	})
	t.Run("kind other than claude or crush", func(t *testing.T) {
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
