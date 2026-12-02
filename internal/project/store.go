package project

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/record"
)

var (
	ErrNotFound  = apperror.New(apperror.NotFound, "project not found")
	ErrExists    = apperror.New(apperror.Conflict, "project exists")
	ErrHasPieces = apperror.New(apperror.Conflict, "project has pieces given to workspaces")
)

type Store struct {
	db *database.DB
}

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) Create(ctx context.Context, p *record.Project, repoIDs []string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		for _, id := range repoIDs {
			if err := tx.Create(&record.ProjectRepo{ProjectID: p.ID, RepoID: id}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if database.IsDuplicate(err) {
		return ErrExists
	}
	if err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	return nil
}

func (s *Store) ListByHost(ctx context.Context, hostID string) ([]record.Project, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.Project
	if err := s.db.Gorm().WithContext(ctx).Where("host_id = ?", hostID).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return out, nil
}

func (s *Store) Links(ctx context.Context, projectIDs []string) ([]record.ProjectRepo, error) {
	if len(projectIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.ProjectRepo
	if err := s.db.Gorm().WithContext(ctx).Where("project_id IN ?", projectIDs).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list project repos: %w", err)
	}
	return out, nil
}

func (s *Store) Get(ctx context.Context, hostID, name string) (record.Project, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var p record.Project
	err := s.db.Gorm().WithContext(ctx).Where("host_id = ? AND name = ?", hostID, name).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record.Project{}, ErrNotFound
	}
	if err != nil {
		return record.Project{}, fmt.Errorf("get project: %w", err)
	}
	return p, nil
}

func (s *Store) ByIDs(ctx context.Context, ids []string) ([]record.Project, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.Project
	if err := s.db.Gorm().WithContext(ctx).Where("id IN ?", ids).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list projects by id: %w", err)
	}
	return out, nil
}

func (s *Store) Delete(ctx context.Context, hostID, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("host_id = ? AND name = ?", hostID, name).Delete(&record.Project{})
	if database.IsRestrictViolation(res.Error) {
		return ErrHasPieces
	}
	if res.Error != nil {
		return fmt.Errorf("delete project: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
