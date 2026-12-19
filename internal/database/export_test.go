package database

import (
	"context"
	"log/slog"
)

type Migration = migration

func Migrations() []Migration { return migrations }

func (m Migration) Form() error { return m.form() }

func MakeMigration(version string, portable, postgres, sqlite []string, sqliteRebuild bool) Migration {
	return migration{version: version, portable: portable, postgres: postgres, sqlite: sqlite, sqliteRebuild: sqliteRebuild}
}

func (d *DB) MigrateFirst(ctx context.Context, logger *slog.Logger, n int) error {
	return d.migrate(ctx, logger, migrations[:n])
}

func (d *DB) MigrateList(ctx context.Context, logger *slog.Logger, list []Migration) error {
	return d.migrate(ctx, logger, list)
}
