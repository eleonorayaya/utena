package database

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/api"
)

func backfillProjectPrefixes(ctx context.Context, tx *gorm.DB) error {
	var rows []struct {
		ID   string
		Name string
	}
	if err := tx.WithContext(ctx).Raw("SELECT id, name FROM projects ORDER BY created_at, id").Scan(&rows).Error; err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, r := range rows {
		prefix := api.DefaultProjectPrefix(r.Name)
		if api.ValidateProjectPrefix(prefix) != nil || taken[prefix] {
			continue
		}
		if prefix == api.UtenaProjectPrefix && r.Name != api.UtenaProjectName {
			continue
		}
		taken[prefix] = true
		if err := tx.WithContext(ctx).Exec("UPDATE projects SET prefix = ? WHERE id = ?", prefix, r.ID).Error; err != nil {
			return fmt.Errorf("set the prefix of project %s: %w", r.Name, err)
		}
		if err := tx.WithContext(ctx).Exec("INSERT INTO id_counters (prefix, last_seq) VALUES (?, 0) ON CONFLICT (prefix) DO NOTHING", prefix).Error; err != nil {
			return fmt.Errorf("start the counter of prefix %s: %w", prefix, err)
		}
	}
	return nil
}
