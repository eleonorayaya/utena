package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
)

const advisoryLockID = 7261839

type migration struct {
	version       string
	portable      []string
	postgres      []string
	sqlite        []string
	sqliteRebuild bool
	after         func(ctx context.Context, tx *gorm.DB) error
}

const timestampToken = "{timestamp}"

func (m migration) statements(d Dialect) []string {
	var list []string
	switch {
	case len(m.portable) > 0:
		list = m.portable
	case d == SQLite:
		list = m.sqlite
	default:
		list = m.postgres
	}
	column := "timestamptz"
	if d == SQLite {
		column = "datetime"
	}
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = strings.ReplaceAll(s, timestampToken, column)
	}
	return out
}

func (m migration) form() error {
	pair := len(m.postgres) > 0 || len(m.sqlite) > 0
	switch {
	case len(m.portable) > 0 && pair:
		return fmt.Errorf("migration %s has both portable and per-database statements", m.version)
	case len(m.portable) == 0 && (len(m.postgres) == 0 || len(m.sqlite) == 0) && m.after == nil:
		return fmt.Errorf("migration %s needs portable statements or both postgres and sqlite statements", m.version)
	case m.sqliteRebuild && !pair:
		return fmt.Errorf("migration %s sets sqliteRebuild without the pair form", m.version)
	}
	return nil
}

var migrations = []migration{
	{
		version: "0001_record",
		portable: []string{
			`CREATE TABLE hosts (
				id text PRIMARY KEY,
				name text NOT NULL UNIQUE,
				endpoint text NOT NULL,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE TABLE repos (
				id text PRIMARY KEY,
				name text NOT NULL UNIQUE,
				url text NOT NULL,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE TABLE workspaces (
				id text PRIMARY KEY,
				name text NOT NULL UNIQUE,
				host_id text NOT NULL REFERENCES hosts (id) ON DELETE RESTRICT,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE TABLE agents (
				id text PRIMARY KEY,
				workspace_id text NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
				name text NOT NULL,
				kind text NOT NULL DEFAULT 'claude' CHECK (kind IN ('claude', 'crush')),
				conversation_id text,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX agents_workspace_id_name_idx ON agents (workspace_id, name)`,
		},
	},
	{
		version: "0002_checkouts",
		portable: []string{
			`CREATE TABLE checkouts (
				id text PRIMARY KEY,
				workspace text NOT NULL,
				repo_id text NOT NULL REFERENCES repos (id) ON DELETE RESTRICT,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX checkouts_workspace_repo_id_idx ON checkouts (workspace, repo_id)`,
		},
	},
	{
		version: "0003_workspace_agents",
		postgres: []string{
			`ALTER TABLE agents ADD COLUMN launch jsonb NOT NULL DEFAULT '{}'`,
		},
		sqlite: []string{
			`ALTER TABLE agents ADD COLUMN launch json_text NOT NULL DEFAULT '{}' CHECK (json_valid(launch))`,
		},
	},
	{
		version: "0004_opencode_kind",
		postgres: []string{
			`DELETE FROM agents WHERE kind = 'crush'`,
			`ALTER TABLE agents DROP CONSTRAINT agents_kind_check`,
			`ALTER TABLE agents ADD CONSTRAINT agents_kind_check CHECK (kind IN ('claude', 'opencode'))`,
		},
		sqlite: []string{
			`CREATE TABLE agents_new (
				id text PRIMARY KEY,
				workspace_id text NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
				name text NOT NULL,
				kind text NOT NULL DEFAULT 'claude' CHECK (kind IN ('claude', 'opencode')),
				conversation_id text,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL,
				launch json_text NOT NULL DEFAULT '{}' CHECK (json_valid(launch))
			)`,
			`INSERT INTO agents_new (id, workspace_id, name, kind, conversation_id, created_at, updated_at, launch)
				SELECT id, workspace_id, name, kind, conversation_id, created_at, updated_at, launch FROM agents WHERE kind <> 'crush'`,
			`DROP TABLE agents`,
			`ALTER TABLE agents_new RENAME TO agents`,
			`CREATE UNIQUE INDEX agents_workspace_id_name_idx ON agents (workspace_id, name)`,
		},
	},
	{
		version: "0005_projects",
		portable: []string{
			`CREATE TABLE projects (
				id text PRIMARY KEY,
				name text NOT NULL,
				host_id text NOT NULL REFERENCES hosts (id) ON DELETE RESTRICT,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX projects_host_id_name_idx ON projects (host_id, name)`,
			`CREATE TABLE project_repos (
				id text PRIMARY KEY,
				project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
				repo_id text NOT NULL REFERENCES repos (id) ON DELETE RESTRICT,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX project_repos_project_id_repo_id_idx ON project_repos (project_id, repo_id)`,
		},
	},
	{
		version: "0006_assignments",
		portable: []string{
			`CREATE TABLE agent_tags (
				id text PRIMARY KEY,
				agent_id text NOT NULL REFERENCES agents (id) ON DELETE CASCADE,
				tag text NOT NULL,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX agent_tags_agent_id_tag_idx ON agent_tags (agent_id, tag)`,
			`CREATE TABLE assignments (
				id text PRIMARY KEY,
				host_id text NOT NULL REFERENCES hosts (id) ON DELETE RESTRICT,
				workspace_id text NOT NULL REFERENCES workspaces (id) ON DELETE RESTRICT,
				project_id text NOT NULL REFERENCES projects (id) ON DELETE RESTRICT,
				piece text NOT NULL,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX assignments_host_id_piece_idx ON assignments (host_id, piece)`,
		},
	},
	{
		version: "0007_assignments_goal",
		portable: []string{
			`ALTER TABLE assignments RENAME COLUMN piece TO goal`,
			`DROP INDEX assignments_host_id_piece_idx`,
			`CREATE UNIQUE INDEX assignments_host_id_goal_idx ON assignments (host_id, goal)`,
		},
	},
	{
		version: "0008_artifacts",
		portable: []string{
			`CREATE TABLE artifacts (
				id text PRIMARY KEY,
				item text NOT NULL,
				name text NOT NULL,
				last_version integer NOT NULL DEFAULT 1,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX artifacts_item_name_idx ON artifacts (item, name)`,
			`CREATE TABLE artifact_versions (
				id text PRIMARY KEY,
				artifact_id text NOT NULL REFERENCES artifacts (id) ON DELETE CASCADE,
				version integer NOT NULL,
				size bigint NOT NULL,
				content_type text NOT NULL,
				sha256 text NOT NULL,
				object_key text NOT NULL,
				created_by text NOT NULL,
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX artifact_versions_artifact_id_version_idx ON artifact_versions (artifact_id, version)`,
		},
	},
	{
		version: "0009_grants",
		portable: []string{
			`CREATE TABLE grants (
				id text PRIMARY KEY,
				principal text NOT NULL,
				resource text NOT NULL CHECK (resource IN ('projects', 'repos', 'hosts', 'workspaces', 'agents', 'work', 'artifacts')),
				scope text NOT NULL,
				action text NOT NULL,
				granted_by text,
				parent text REFERENCES grants (id) ON DELETE CASCADE,
				source text NOT NULL CHECK (source IN ('event', 'delegation', 'person')),
				created_at {timestamp} NOT NULL
			)`,
			`CREATE INDEX grants_principal_idx ON grants (principal)`,
			`CREATE INDEX grants_parent_idx ON grants (parent)`,
			`CREATE UNIQUE INDEX grants_root_idx ON grants (principal, resource, scope, action) WHERE parent IS NULL`,
		},
	},
	{
		version: "0010_people",
		portable: []string{
			`CREATE TABLE people (
				id text PRIMARY KEY,
				name text NOT NULL,
				subject text NOT NULL DEFAULT '',
				first_seen {timestamp} NOT NULL,
				last_seen {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX people_name_idx ON people (name)`,
			`CREATE INDEX people_subject_idx ON people (subject)`,
		},
	},
	{
		version: "0011_agent_session",
		portable: []string{
			`ALTER TABLE agents ADD COLUMN session_id text NOT NULL DEFAULT ''`,
			`UPDATE agents SET session_id = conversation_id WHERE kind = 'claude' AND conversation_id IS NOT NULL AND conversation_id <> ''`,
			`CREATE UNIQUE INDEX agents_session_id_idx ON agents (session_id) WHERE session_id <> ''`,
		},
	},
	{
		version: "0012_comments",
		portable: []string{
			`CREATE TABLE reviews (
				id text PRIMARY KEY,
				item text NOT NULL,
				number integer NOT NULL,
				author text NOT NULL,
				body text NOT NULL,
				send_back boolean NOT NULL,
				created_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX reviews_item_number_idx ON reviews (item, number)`,
			`CREATE TABLE comments (
				id text PRIMARY KEY,
				item text NOT NULL,
				number integer NOT NULL,
				artifact_version_id text NOT NULL REFERENCES artifact_versions (id) ON DELETE CASCADE,
				parent_id text REFERENCES comments (id) ON DELETE CASCADE,
				author text NOT NULL,
				body text NOT NULL,
				line_from integer,
				line_to integer,
				quote text,
				cur_version integer,
				cur_from integer,
				cur_to integer,
				review_id text REFERENCES reviews (id),
				sent_at {timestamp},
				resolved_by text,
				resolved_in integer,
				resolved_at {timestamp},
				created_at {timestamp} NOT NULL,
				updated_at {timestamp} NOT NULL
			)`,
			`CREATE UNIQUE INDEX comments_item_number_idx ON comments (item, number)`,
			`CREATE INDEX comments_artifact_version_id_idx ON comments (artifact_version_id)`,
			`CREATE INDEX comments_parent_id_idx ON comments (parent_id)`,
		},
	},
	{
		version: "0013_project_prefix",
		portable: []string{
			`ALTER TABLE projects ADD COLUMN prefix text NOT NULL DEFAULT ''`,
			`CREATE UNIQUE INDEX projects_prefix_idx ON projects (prefix) WHERE prefix <> ''`,
			`CREATE TABLE id_counters (
				prefix text PRIMARY KEY,
				last_seq bigint NOT NULL
			)`,
		},
		after: backfillProjectPrefixes,
	},
	{
		version: "0014_project_prefix_all",
		after:   backfillMissingPrefixes,
	},
	{
		version:  "0015_project_base",
		portable: []string{`ALTER TABLE projects ADD COLUMN base text NOT NULL DEFAULT ''`},
	},
}

func (d *DB) Migrate(ctx context.Context, logger *slog.Logger) error {
	return d.migrate(ctx, logger, migrations)
}

func (d *DB) migrate(ctx context.Context, logger *slog.Logger, list []migration) error {
	for _, m := range list {
		if err := m.form(); err != nil {
			return err
		}
		applied, err := d.apply(ctx, m)
		if err != nil {
			return fmt.Errorf("migration %s: %w", m.version, err)
		}
		if applied {
			logger.InfoContext(ctx, "migration applied", "version", m.version)
		}
	}
	return nil
}

func (d *DB) bootstrapSQL() string {
	return strings.ReplaceAll(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY,
		applied_at {timestamp} NOT NULL
	)`, timestampToken, map[Dialect]string{Postgres: "timestamptz", SQLite: "datetime"}[d.dialect])
}

func (d *DB) apply(ctx context.Context, m migration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	if d.dialect == SQLite && m.sqliteRebuild {
		return d.applyRebuild(ctx, m)
	}
	applied := false
	err := d.gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if d.dialect == Postgres {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", advisoryLockID).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(d.bootstrapSQL()).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Raw("SELECT count(*) FROM schema_migrations WHERE version = ?", m.version).Scan(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		for _, s := range m.statements(d.dialect) {
			if err := tx.Exec(s).Error; err != nil {
				return err
			}
		}
		if m.after != nil {
			if err := m.after(ctx, tx); err != nil {
				return err
			}
		}
		if err := tx.Exec("INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)", m.version, time.Now().UTC()).Error; err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied, err
}

func (d *DB) applyRebuild(ctx context.Context, m migration) (applied bool, err error) {
	conn, err := d.sql.Conn(ctx)
	if err != nil {
		return false, err
	}
	discard := true
	inTx := false
	defer func() {
		if inTx {
			_, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")
		}
		if discard {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		_ = conn.Close()
	}()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return false, err
	}
	inTx = true
	if _, err := conn.ExecContext(ctx, d.bootstrapSQL()); err != nil {
		return false, err
	}
	var count int64
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations WHERE version = ?", m.version).Scan(&count); err != nil {
		return false, err
	}
	if count == 0 {
		for _, s := range m.statements(d.dialect) {
			if _, err := conn.ExecContext(ctx, s); err != nil {
				return false, err
			}
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)", m.version, time.Now().UTC()); err != nil {
			return false, err
		}
		if err := foreignKeyCheck(ctx, conn); err != nil {
			return false, err
		}
		applied = true
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	inTx = false
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return false, err
	}
	discard = false
	return applied, nil
}

func foreignKeyCheck(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		return errors.New("foreign key check failed: the rebuild left a row without its parent")
	}
	return rows.Err()
}
