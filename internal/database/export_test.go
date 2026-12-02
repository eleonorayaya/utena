package database

import (
	"context"
	"log/slog"
)

func (d *DB) MigrateFirst(ctx context.Context, logger *slog.Logger, n int) error {
	return d.migrate(ctx, logger, migrations[:n])
}
