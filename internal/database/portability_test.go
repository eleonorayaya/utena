package database_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/record"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestMigrations_EveryMigrationHasExactlyOneForm(t *testing.T) {
	t.Parallel()
	for _, m := range database.Migrations() {
		assert.NoError(t, m.Form())
	}
}

func TestMigrations_AnythingButOneOfTheTwoFormsIsRejected(t *testing.T) {
	t.Parallel()
	stmts := []string{"SELECT 1"}

	assert.NoError(t, database.MakeMigration("a", stmts, nil, nil, false).Form())
	assert.NoError(t, database.MakeMigration("a", nil, stmts, stmts, false).Form())
	assert.NoError(t, database.MakeMigration("a", nil, stmts, stmts, true).Form())
	assert.Error(t, database.MakeMigration("a", nil, nil, nil, false).Form(), "empty")
	assert.Error(t, database.MakeMigration("a", stmts, stmts, stmts, false).Form(), "both forms")
	assert.Error(t, database.MakeMigration("a", stmts, stmts, nil, false).Form(), "portable and one database")
	assert.Error(t, database.MakeMigration("a", nil, stmts, nil, false).Form(), "postgres only")
	assert.Error(t, database.MakeMigration("a", nil, nil, stmts, false).Form(), "sqlite only")
	assert.Error(t, database.MakeMigration("a", stmts, nil, nil, true).Form(), "rebuild with portable")
}

func TestMigrate_AMigrationInTheOldStyleIsRefusedBeforeItRuns(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)

	err := db.MigrateList(context.Background(), testsupport.Logger(), []database.Migration{database.MakeMigration("x", nil, nil, nil, false)})

	require.Error(t, err)
	assert.Empty(t, tablesAmong(t, db, "schema_migrations"))
}

// rebuildAgents is a later migration that adds a third agent kind. SQLite cannot
// change a CHECK in place, so it rebuilds the table other tables reference.
func rebuildAgents(version string, copyWhere string) database.Migration {
	return database.MakeMigration(version, nil,
		[]string{
			"ALTER TABLE agents DROP CONSTRAINT agents_kind_check",
			"ALTER TABLE agents ADD CONSTRAINT agents_kind_check CHECK (kind IN ('claude', 'opencode', 'gemini'))",
		},
		[]string{
			`CREATE TABLE agents_new (
				id text PRIMARY KEY,
				workspace_id text NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
				name text NOT NULL,
				kind text NOT NULL DEFAULT 'claude' CHECK (kind IN ('claude', 'opencode', 'gemini')),
				conversation_id text,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL,
				launch json_text NOT NULL DEFAULT '{}' CHECK (json_valid(launch))
			)`,
			"INSERT INTO agents_new (id, workspace_id, name, kind, conversation_id, created_at, updated_at, launch) SELECT id, workspace_id, name, kind, conversation_id, created_at, updated_at, launch FROM agents " + copyWhere,
			"DROP TABLE agents",
			"ALTER TABLE agents_new RENAME TO agents",
			"CREATE UNIQUE INDEX agents_workspace_id_name_idx ON agents (workspace_id, name)",
		},
		true)
}

func withRebuild(m database.Migration) []database.Migration {
	return append(append([]database.Migration{}, database.Migrations()...), m)
}

func seedAgentsWithTags(t *testing.T, db *database.DB) {
	t.Helper()
	g := db.Gorm()
	require.NoError(t, db.MigrateFirst(context.Background(), testsupport.Logger(), len(database.Migrations())))
	for _, stmt := range []string{
		"INSERT INTO hosts (id, name, endpoint, created_at, updated_at) VALUES ('h1', 'box', 'e', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO workspaces (id, name, host_id, created_at, updated_at) VALUES ('w1', 'demo', 'h1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a1', 'w1', 'impl', 'claude', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a2', 'w1', 'scratch', 'opencode', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO agent_tags (id, agent_id, tag, created_at, updated_at) VALUES ('t1', 'a1', 'role:impl', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
		"INSERT INTO agent_tags (id, agent_id, tag, created_at, updated_at) VALUES ('t2', 'a2', 'role:aux', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)",
	} {
		require.NoError(t, g.Exec(stmt).Error, stmt)
	}
}

func TestMigrate_ARebuildKeepsTheRowsOfTheTablesThatReferenceTheRebuiltOne(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	seedAgentsWithTags(t, db)
	g := db.Gorm()
	before := testsupport.Schema(t, db)
	require.Len(t, before["agent_tags"].ForeignKeys, 1)

	require.NoError(t, db.MigrateList(context.Background(), testsupport.Logger(), withRebuild(rebuildAgents("0099_gemini", ""))))

	assert.Equal(t, []string{"role:aux", "role:impl"}, strs(t, g, "SELECT tag FROM agent_tags"))
	assert.Equal(t, []string{"impl", "scratch"}, strs(t, g, "SELECT name FROM agents"))
	assert.NoError(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a3', 'w1', 'new', 'gemini', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	assert.Error(t, g.Exec("INSERT INTO agents (id, workspace_id, name, kind, created_at, updated_at) VALUES ('a4', 'w1', 'bad', 'gpt', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)").Error)
	assert.Equal(t, before["agent_tags"], testsupport.Schema(t, db)["agent_tags"])
	assert.Equal(t, before["agents"].ForeignKeys, testsupport.Schema(t, db)["agents"].ForeignKeys)
	assert.Contains(t, strs(t, g, "SELECT version FROM schema_migrations"), "0099_gemini")
	assert.True(t, database.IsRestrictViolation(g.Exec("DELETE FROM hosts WHERE id = 'h1'").Error), "foreign keys are enforced after the rebuild")
}

func TestMigrate_ARebuildThatLosesAParentRowFailsAndLeavesTheOldSchemaAndRows(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDB(t)
	seedAgentsWithTags(t, db)
	g := db.Gorm()
	before := testsupport.Schema(t, db)
	var list []database.Migration
	testsupport.OnDialect(t, db, testsupport.Arms{
		// The copy skips one agent, so agent_tags is left with a row without its parent.
		SQLite: func(t testing.TB) { list = withRebuild(rebuildAgents("0099_lossy", "WHERE name <> 'impl'")) },
		// Postgres has no such check; the equivalent is a statement the existing rows violate.
		Postgres: func(t testing.TB) {
			list = withRebuild(database.MakeMigration("0099_lossy", nil,
				[]string{"ALTER TABLE agents ADD CONSTRAINT agents_only_gemini CHECK (kind = 'gemini')"},
				[]string{"SELECT 1"}, false))
		},
	})

	err := db.MigrateList(context.Background(), testsupport.Logger(), list)

	require.Error(t, err)
	assert.Equal(t, before, testsupport.Schema(t, db))
	assert.Equal(t, []string{"impl", "scratch"}, strs(t, g, "SELECT name FROM agents"))
	assert.Equal(t, []string{"role:aux", "role:impl"}, strs(t, g, "SELECT tag FROM agent_tags"))
	assert.NotContains(t, strs(t, g, "SELECT version FROM schema_migrations"), "0099_lossy")
	testsupport.OnDialect(t, db, testsupport.Arms{
		Postgres: func(t testing.TB) {},
		SQLite: func(t testing.TB) {
			testsupport.OnConnections(t, db, 3, func(c *gorm.DB) {
				var on int
				require.NoError(t, c.Raw("PRAGMA foreign_keys").Row().Scan(&on))
				assert.Equal(t, 1, on, "foreign_keys is on for every pooled connection")
			})
		},
	})
}

func twoStarters(t *testing.T, list []database.Migration, prepare func(first *database.DB)) (*captureLog, *captureLog) {
	t.Helper()
	url := testsupport.NewDatabaseURL(t)
	a := testsupport.OpenURL(t, url, testsupport.Settings{})
	b := testsupport.OpenURL(t, url, testsupport.Settings{})
	if prepare != nil {
		prepare(a)
	}
	logA, logB := &captureLog{}, &captureLog{}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, s := range []struct {
		db  *database.DB
		log *captureLog
	}{{a, logA}, {b, logB}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = s.db.MigrateList(context.Background(), s.log.logger(), list)
		}()
	}
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	return logA, logB
}

func TestMigrate_TwoStartersAtOnceApplyEachVersionOnce(t *testing.T) {
	t.Parallel()

	logA, logB := twoStarters(t, database.Migrations(), nil)

	for _, version := range versions {
		assert.Equal(t, 1, logA.count("migration applied", "version="+version)+logB.count("migration applied", "version="+version), version)
	}
}

func TestMigrate_TwoStartersAtOnceApplyARebuildOnce(t *testing.T) {
	t.Parallel()
	list := withRebuild(rebuildAgents("0099_gemini", ""))

	logA, logB := twoStarters(t, list, func(first *database.DB) {
		require.NoError(t, first.MigrateFirst(context.Background(), testsupport.Logger(), len(versions)))
	})

	assert.Equal(t, 1, logA.count("migration applied", "version=0099_gemini")+logB.count("migration applied", "version=0099_gemini"))
	assert.Equal(t, 0, logA.count("migration applied", "version=0006_assignments")+logB.count("migration applied", "version=0006_assignments"))
}

func TestMigrate_DeclaredTypesAndConnectionSettings(t *testing.T) {
	t.Parallel()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()

	testsupport.OnDialect(t, db, testsupport.Arms{
		Postgres: func(t testing.TB) {
			var types []string
			require.NoError(t, g.Raw(`SELECT DISTINCT data_type FROM information_schema.columns
				WHERE table_schema = 'public' AND column_name IN ('created_at', 'updated_at', 'applied_at')`).Scan(&types).Error)
			assert.Equal(t, []string{"timestamp with time zone"}, types, "{timestamp} must not change the deployed DDL")
			var launch string
			require.NoError(t, g.Raw("SELECT udt_name FROM information_schema.columns WHERE table_name = 'agents' AND column_name = 'launch'").Scan(&launch).Error)
			assert.Equal(t, "jsonb", launch)
		},
		SQLite: func(t testing.TB) {
			var types []string
			require.NoError(t, g.Raw(`SELECT DISTINCT type FROM pragma_table_info('hosts') WHERE name IN ('created_at', 'updated_at')
				UNION SELECT type FROM pragma_table_info('schema_migrations') WHERE name = 'applied_at'`).Scan(&types).Error)
			assert.Equal(t, []string{"datetime"}, types)
			var launch string
			require.NoError(t, g.Raw("SELECT type FROM pragma_table_info('agents') WHERE name = 'launch'").Scan(&launch).Error)
			assert.Equal(t, "json_text", launch)
			testsupport.OnConnections(t, db, 3, func(c *gorm.DB) {
				var fk, busy int
				var mode string
				require.NoError(t, c.Raw("PRAGMA foreign_keys").Row().Scan(&fk))
				require.NoError(t, c.Raw("PRAGMA journal_mode").Row().Scan(&mode))
				require.NoError(t, c.Raw("PRAGMA busy_timeout").Row().Scan(&busy))
				assert.Equal(t, 1, fk)
				assert.Equal(t, "wal", mode)
				assert.Equal(t, int(testsupport.DefaultTimeout.Milliseconds()), busy)
			})
		},
	})
}

func TestDB_ARestartKeepsTheRowsAndAppliesNothing(t *testing.T) {
	t.Parallel()
	databaseURL := testsupport.NewDatabaseURL(t)
	first := testsupport.OpenURL(t, databaseURL, testsupport.Settings{})
	require.NoError(t, first.Migrate(context.Background(), testsupport.Logger()))
	require.NoError(t, first.Gorm().Create(&record.Host{Name: "box", Endpoint: "unix:///box.sock"}).Error)
	require.NoError(t, first.Close())

	second := testsupport.OpenURL(t, databaseURL, testsupport.Settings{})
	log := &captureLog{}
	require.NoError(t, second.Migrate(context.Background(), log.logger()))

	assert.Equal(t, 0, log.count("migration applied", ""))
	assert.Equal(t, []string{"box"}, strs(t, second.Gorm(), "SELECT name FROM hosts"))
	assert.Equal(t, versions, strs(t, second.Gorm(), "SELECT version FROM schema_migrations"))
}

func TestDB_TimestampsAndLaunchRoundTrip(t *testing.T) {
	t.Parallel()
	g := testsupport.NewMigratedDB(t).Gorm()

	before := time.Now()
	host := &record.Host{Name: "box", Endpoint: "e"}
	require.NoError(t, g.Create(host).Error)
	after := time.Now()
	var got record.Host
	require.NoError(t, g.First(&got, "id = ?", host.ID).Error)

	assert.False(t, got.CreatedAt.Before(before.Add(-time.Millisecond)), "%v before %v", got.CreatedAt, before)
	assert.False(t, got.CreatedAt.After(after.Add(time.Millisecond)), "%v after %v", got.CreatedAt, after)

	ws := &record.Workspace{Name: "w", HostID: host.ID}
	require.NoError(t, g.Create(ws).Error)
	launch := `{"model":"m","args":["a","b"],"nested":{"z":1,"a":2}}`
	agent := &record.Agent{WorkspaceID: ws.ID, Name: "a", Launch: record.JSON(launch)}
	require.NoError(t, g.Create(agent).Error)
	var back record.Agent
	require.NoError(t, g.First(&back, "id = ?", agent.ID).Error)
	assert.JSONEq(t, launch, string(back.Launch))

	assert.Error(t, g.Create(&record.Agent{WorkspaceID: ws.ID, Name: "bad", Launch: record.JSON("{not json")}).Error, "invalid JSON is refused")
}

func TestMigrate_AStuckDatabaseFailsWithinTheTimeout(t *testing.T) {
	t.Parallel()
	databaseURL := testsupport.NewDatabaseURL(t)
	run := testsupport.NewDB(t)
	var db *database.DB
	testsupport.OnDialect(t, run, testsupport.Arms{
		Postgres: func(t testing.TB) {
			u, err := url.Parse(databaseURL)
			require.NoError(t, err)
			forwarder := testsupport.NewForwarder(t, u.Host)
			u.Host = forwarder.Addr
			forwarder.Stall()
			db = testsupport.OpenURL(t, u.String(), testsupport.Settings{Timeout: 300 * time.Millisecond})
		},
		// A locked file does not fail SELECT 1, so the startup Migrate, which takes the write lock, is what fails.
		SQLite: func(t testing.TB) {
			db = testsupport.OpenURL(t, databaseURL, testsupport.Settings{Timeout: 300 * time.Millisecond})
			testsupport.HoldWriteLock(t, databaseURL)
		},
	})

	start := time.Now()
	err := db.Migrate(context.Background(), testsupport.Logger())

	require.Error(t, err)
	assert.Less(t, time.Since(start), 3*time.Second)
}

func TestDB_TheCapIsAppliedByBothConstructors(t *testing.T) {
	t.Parallel()
	pg, err := database.NewPostgres("postgres://u:p@127.0.0.1:1/d", time.Second, 3, testsupport.Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pg.Close() })
	lite, err := database.NewSQLite(testSQLitePath(t), time.Second, 5, testsupport.Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = lite.Close() })

	assert.Equal(t, 3, pg.Stats().MaxOpenConnections)
	assert.Equal(t, 5, lite.Stats().MaxOpenConnections)
	assert.Equal(t, database.Postgres, pg.Dialect())
	assert.Equal(t, database.SQLite, lite.Dialect())
}

func TestDB_TheCapHoldsUnderLoadWithThePeakForced(t *testing.T) {
	t.Parallel()
	const capacity, workers = 3, 30
	databaseURL := testsupport.NewDatabaseURL(t)
	db := testsupport.OpenURL(t, databaseURL, testsupport.Settings{MaxConnections: capacity})
	require.NoError(t, db.Migrate(context.Background(), testsupport.Logger()))
	release := make(chan struct{})
	var inBody, maxBody atomic.Int64
	errs := make(chan error, workers)
	for range workers {
		go func() {
			errs <- db.Gorm().Transaction(func(tx *gorm.DB) error {
				n := inBody.Add(1)
				for {
					m := maxBody.Load()
					if n <= m || maxBody.CompareAndSwap(m, n) {
						break
					}
				}
				<-release
				inBody.Add(-1)
				return tx.Exec("SELECT 1").Error
			})
		}()
	}

	peak := 0
	require.Eventually(t, func() bool {
		s := db.Stats()
		peak = max(peak, s.InUse)
		return s.InUse == capacity && s.WaitCount >= workers-capacity
	}, 5*time.Second, time.Millisecond)
	serverSide := 0
	testsupport.OnDialect(t, db, testsupport.Arms{
		Postgres: func(t testing.TB) { serverSide = testsupport.PostgresConnections(t, databaseURL) },
		SQLite:   func(t testing.TB) {},
	})
	close(release)
	for range workers {
		require.NoError(t, <-errs)
	}

	assert.Equal(t, capacity, peak)
	assert.LessOrEqual(t, db.Stats().OpenConnections, capacity)
	testsupport.OnDialect(t, db, testsupport.Arms{
		Postgres: func(t testing.TB) {
			assert.EqualValues(t, capacity, maxBody.Load(), "three bodies run at once")
			assert.Equal(t, capacity, serverSide, "server-side connections while held")
		},
		// _txlock=immediate lets one transaction body run at a time, the other connections wait in BEGIN.
		SQLite: func(t testing.TB) { assert.LessOrEqual(t, maxBody.Load(), int64(capacity)) },
	})
}

func TestDB_ExhaustingThePoolEndsInATimeoutNotAHang(t *testing.T) {
	t.Parallel()
	db := testsupport.NewDBWith(t, testsupport.Settings{MaxConnections: 2, Timeout: 300 * time.Millisecond})
	testsupport.HoldConnections(t, db, 2)

	start := time.Now()
	err := db.Ping(context.Background())

	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 3*time.Second)
	assert.Equal(t, 2, db.Stats().OpenConnections)
}

func TestRecordServer_ThirtyConcurrentCallsWithACapOfThreeAllSucceed(t *testing.T) {
	t.Parallel()
	rec := testsupport.NewRecordServerWith(t, testsupport.Settings{MaxConnections: 3})
	var wg sync.WaitGroup
	statuses := make([]int, 30)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var req *http.Request
			var err error
			if i%2 == 0 {
				req, err = http.NewRequest(http.MethodGet, rec.URL+"/hosts", nil)
			} else {
				req, err = http.NewRequest(http.MethodPost, rec.URL+"/hosts", jsonBody(fmt.Sprintf(`{"name":"box-%d","endpoint":"unix:///box-%d.sock"}`, i, i)))
			}
			if err != nil {
				return
			}
			resp, err := rec.HTTP.Do(req)
			if err != nil {
				return
			}
			_ = resp.Body.Close()
			statuses[i] = resp.StatusCode
		}()
	}
	wg.Wait()

	for i, status := range statuses {
		if i%2 == 0 {
			assert.Equal(t, http.StatusOK, status, i)
		} else {
			assert.Equal(t, http.StatusCreated, status, i)
		}
	}
	assert.LessOrEqual(t, rec.DB.Stats().OpenConnections, 3)
}
