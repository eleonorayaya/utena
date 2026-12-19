package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestMigrate_0013GivesExistingProjectsAPrefixAndKeepsTheirRows(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 12))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), ('h2', 'lab', 'unix:///l', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	for _, p := range [][3]string{{"p1", "utena", "h1"}, {"p2", "alpha", "h1"}, {"p3", "9lives", "h1"}, {"p4", "web-2", "h1"}, {"p5", "alpha", "h2"}, {"p6", "ut", "h1"}} {
		require.NoError(t, g.Exec("INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)", p[0], p[1], p[2]).Error)
	}

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 13))

	assert.Equal(t, []string{"p1:utena:ut", "p2:alpha:alpha", "p3:9lives:", "p4:web-2:", "p5:alpha:", "p6:ut:"}, strs(t, g, "SELECT id || ':' || name || ':' || prefix FROM projects ORDER BY id"))
	assert.Equal(t, []string{"alpha:0", "ut:0"}, strs(t, g, "SELECT prefix || ':' || last_seq FROM id_counters ORDER BY prefix"))
}

func TestMigrate_0014GivesEveryPrefixlessProjectAUniqueValidPrefixAndCounter(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	g := db.Gorm()
	ctx := context.Background()
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 12))
	require.NoError(t, g.Exec("INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'unix:///s', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP), ('h2', 'lab', 'unix:///l', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	for _, p := range [][3]string{{"p1", "utena", "h1"}, {"p2", "alpha", "h1"}, {"p3", "9lives", "h1"}, {"p4", "web-2", "h1"}, {"p5", "alpha", "h2"}, {"p6", "ut", "h1"}, {"p7", "web", "h1"}, {"p8", "1", "h1"}, {"p9", "a-very-long-project-name-indeed-2", "h1"}} {
		require.NoError(t, g.Exec("INSERT INTO projects (id, name, host_id, created_at, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)", p[0], p[1], p[2]).Error)
	}
	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 13))

	require.NoError(t, db.MigrateFirst(ctx, testsupport.Logger(), 14))

	assert.Equal(t, []string{"p1:utena:ut", "p2:alpha:alpha", "p3:9lives:p1", "p4:web-2:p2", "p5:alpha:p3", "p6:ut:p4", "p7:web:web", "p8:1:p5", "p9:a-very-long-project-name-indeed-2:a-very-long-project"}, strs(t, g, "SELECT id || ':' || name || ':' || prefix FROM projects ORDER BY id"))
	assert.Equal(t, int64(9), count(t, g, "SELECT count(DISTINCT prefix) FROM projects"))
	assert.Equal(t, int64(9), count(t, g, "SELECT count(*) FROM id_counters"))
	assert.Equal(t, int64(0), count(t, g, "SELECT count(*) FROM projects WHERE prefix NOT IN (SELECT prefix FROM id_counters)"))
}

func count(t *testing.T, g *gorm.DB, query string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, g.Raw(query).Scan(&n).Error)
	return n
}

func TestMigrate_0013HasTheUniquePrefixIndexAndTheCounterTable(t *testing.T) {
	t.Parallel()
	schema := testsupport.Schema(t, testsupport.NewMigratedDB(t))

	assert.Contains(t, schema["projects"].Indexes, testsupport.Index{Name: "projects_prefix_idx", Unique: true, Columns: []string{"prefix"}})
	assert.NotEmpty(t, schema["id_counters"].Columns)
}
