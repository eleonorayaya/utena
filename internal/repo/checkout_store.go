package repo

import (
	"context"
	"fmt"

	"gorm.io/gorm/clause"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/record"
)

type CheckoutStore struct {
	db *database.DB
}

func NewCheckoutStore(db *database.DB) *CheckoutStore { return &CheckoutStore{db: db} }

func (s *CheckoutStore) Upsert(ctx context.Context, workspace, repoID string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	c := record.Checkout{Workspace: workspace, RepoID: repoID}
	err := s.db.Gorm().WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "workspace"}, {Name: "repo_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"updated_at"}),
	}).Create(&c).Error
	if database.IsRestrictViolation(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("record checkout: %w", err)
	}
	return nil
}

func (s *CheckoutStore) ListByRepo(ctx context.Context, repoID string) ([]record.Checkout, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.Checkout
	if err := s.db.Gorm().WithContext(ctx).Where("repo_id = ?", repoID).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list checkouts: %w", err)
	}
	return out, nil
}

func (s *CheckoutStore) DeleteByWorkspace(ctx context.Context, workspace string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	if err := s.db.Gorm().WithContext(ctx).Where("workspace = ?", workspace).Delete(&record.Checkout{}).Error; err != nil {
		return fmt.Errorf("clear checkouts: %w", err)
	}
	return nil
}
