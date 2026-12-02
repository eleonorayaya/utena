package database

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

const advisoryLockID = 7261839

type migration struct {
	version    string
	statements []string
}

var migrations = []migration{
	{
		version: "0001_record",
		statements: []string{
			`CREATE TABLE hosts (
				id text PRIMARY KEY,
				name text NOT NULL UNIQUE,
				endpoint text NOT NULL,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE TABLE repos (
				id text PRIMARY KEY,
				name text NOT NULL UNIQUE,
				url text NOT NULL,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE TABLE workspaces (
				id text PRIMARY KEY,
				name text NOT NULL UNIQUE,
				host_id text NOT NULL REFERENCES hosts (id) ON DELETE RESTRICT,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE TABLE agents (
				id text PRIMARY KEY,
				workspace_id text NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
				name text NOT NULL,
				kind text NOT NULL DEFAULT 'claude' CHECK (kind IN ('claude', 'crush')),
				conversation_id text,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE UNIQUE INDEX agents_workspace_id_name_idx ON agents (workspace_id, name)`,
		},
	},
	{
		version: "0002_checkouts",
		statements: []string{
			`CREATE TABLE checkouts (
				id text PRIMARY KEY,
				workspace text NOT NULL,
				repo_id text NOT NULL REFERENCES repos (id) ON DELETE RESTRICT,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE UNIQUE INDEX checkouts_workspace_repo_id_idx ON checkouts (workspace, repo_id)`,
		},
	},
	{
		version: "0003_workspace_agents",
		statements: []string{
			`ALTER TABLE agents ADD COLUMN launch jsonb NOT NULL DEFAULT '{}'`,
		},
	},
	{
		version: "0004_opencode_kind",
		statements: []string{
			`DELETE FROM agents WHERE kind = 'crush'`,
			`ALTER TABLE agents DROP CONSTRAINT agents_kind_check`,
			`ALTER TABLE agents ADD CONSTRAINT agents_kind_check CHECK (kind IN ('claude', 'opencode'))`,
		},
	},
	{
		version: "0005_projects",
		statements: []string{
			`CREATE TABLE projects (
				id text PRIMARY KEY,
				name text NOT NULL,
				host_id text NOT NULL REFERENCES hosts (id) ON DELETE RESTRICT,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE UNIQUE INDEX projects_host_id_name_idx ON projects (host_id, name)`,
			`CREATE TABLE project_repos (
				id text PRIMARY KEY,
				project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
				repo_id text NOT NULL REFERENCES repos (id) ON DELETE RESTRICT,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE UNIQUE INDEX project_repos_project_id_repo_id_idx ON project_repos (project_id, repo_id)`,
		},
	},
	{
		version: "0006_assignments",
		statements: []string{
			`CREATE TABLE agent_tags (
				id text PRIMARY KEY,
				agent_id text NOT NULL REFERENCES agents (id) ON DELETE CASCADE,
				tag text NOT NULL,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE UNIQUE INDEX agent_tags_agent_id_tag_idx ON agent_tags (agent_id, tag)`,
			`CREATE TABLE assignments (
				id text PRIMARY KEY,
				host_id text NOT NULL REFERENCES hosts (id) ON DELETE RESTRICT,
				workspace_id text NOT NULL REFERENCES workspaces (id) ON DELETE RESTRICT,
				project_id text NOT NULL REFERENCES projects (id) ON DELETE RESTRICT,
				piece text NOT NULL,
				created_at timestamptz NOT NULL,
				updated_at timestamptz NOT NULL
			)`,
			`CREATE UNIQUE INDEX assignments_host_id_piece_idx ON assignments (host_id, piece)`,
		},
	},
}

func (d *DB) Migrate(ctx context.Context, logger *slog.Logger) error {
	return d.migrate(ctx, logger, migrations)
}

func (d *DB) migrate(ctx context.Context, logger *slog.Logger, list []migration) error {
	for _, m := range list {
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

func (d *DB) apply(ctx context.Context, m migration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	applied := false
	err := d.gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", advisoryLockID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
			version text PRIMARY KEY,
			applied_at timestamptz NOT NULL
		)`).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Raw("SELECT count(*) FROM schema_migrations WHERE version = ?", m.version).Scan(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		for _, s := range m.statements {
			if err := tx.Exec(s).Error; err != nil {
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
