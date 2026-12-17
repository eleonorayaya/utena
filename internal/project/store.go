package project

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
)

var (
	ErrNotFound = apperror.New(apperror.NotFound, "project not found")
	ErrExists   = apperror.New(apperror.Conflict, "project exists")
	ErrHasGoals = apperror.New(apperror.Conflict, "project has goals given to workspaces")
)

type Store struct {
	db *database.DB
}

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) Create(ctx context.Context, p *model.Project, repoIDs []string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		for _, id := range repoIDs {
			if err := tx.Create(&model.ProjectRepo{ProjectID: p.ID, RepoID: id}).Error; err != nil {
				return err
			}
		}
		if p.Prefix == "" {
			return nil
		}
		return tx.Exec("INSERT INTO id_counters (prefix, last_seq) VALUES (?, 0) ON CONFLICT (prefix) DO NOTHING", p.Prefix).Error
	})
	if database.IsDuplicate(err) {
		return ErrExists
	}
	if err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	return nil
}

func (s *Store) ListByHost(ctx context.Context, hostID string) ([]model.Project, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.Project
	if err := s.db.Gorm().WithContext(ctx).Where("host_id = ?", hostID).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return out, nil
}

func (s *Store) Links(ctx context.Context, projectIDs []string) ([]model.ProjectRepo, error) {
	if len(projectIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.ProjectRepo
	if err := s.db.Gorm().WithContext(ctx).Where("project_id IN ?", projectIDs).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list project repos: %w", err)
	}
	return out, nil
}

func (s *Store) Get(ctx context.Context, hostID, name string) (model.Project, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var p model.Project
	err := s.db.Gorm().WithContext(ctx).Where("host_id = ? AND name = ?", hostID, name).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Project{}, ErrNotFound
	}
	if err != nil {
		return model.Project{}, fmt.Errorf("get project: %w", err)
	}
	return p, nil
}

func (s *Store) ByName(ctx context.Context, name string) (model.Project, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var p model.Project
	err := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Order("created_at, id").Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Project{}, ErrNotFound
	}
	if err != nil {
		return model.Project{}, fmt.Errorf("get project by name: %w", err)
	}
	return p, nil
}

func (s *Store) ByPrefix(ctx context.Context, prefix string) (model.Project, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var p model.Project
	err := s.db.Gorm().WithContext(ctx).Where("prefix = ?", prefix).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Project{}, ErrNotFound
	}
	if err != nil {
		return model.Project{}, fmt.Errorf("get project by prefix: %w", err)
	}
	return p, nil
}

func (s *Store) NextSeq(ctx context.Context, name string) (string, int64, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out struct {
		Prefix  string
		LastSeq int64
	}
	res := s.db.Gorm().WithContext(ctx).Raw(
		`UPDATE id_counters SET last_seq = last_seq + 1
		WHERE prefix = (SELECT prefix FROM projects WHERE name = ? AND prefix <> '' ORDER BY created_at, id LIMIT 1)
		RETURNING prefix, last_seq`, name).Scan(&out)
	if res.Error != nil {
		return "", 0, fmt.Errorf("take the next id of project %s: %w", name, res.Error)
	}
	if res.RowsAffected == 0 {
		return "", 0, ErrNotFound
	}
	return out.Prefix, out.LastSeq, nil
}

// Prefixes lists the goal-id prefixes of all projects, sorted.
func (s *Store) Prefixes(ctx context.Context) ([]string, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []string
	if err := s.db.Gorm().WithContext(ctx).Model(&model.Project{}).Where("prefix <> ''").Distinct().Order("prefix").Pluck("prefix", &out).Error; err != nil {
		return nil, fmt.Errorf("list project prefixes: %w", err)
	}
	return out, nil
}

func (s *Store) ByIDs(ctx context.Context, ids []string) ([]model.Project, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.Project
	if err := s.db.Gorm().WithContext(ctx).Where("id IN ?", ids).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list projects by id: %w", err)
	}
	return out, nil
}

func (s *Store) Delete(ctx context.Context, hostID, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("host_id = ? AND name = ?", hostID, name).Delete(&model.Project{})
	if database.IsRestrictViolation(res.Error) {
		return ErrHasGoals
	}
	if res.Error != nil {
		return fmt.Errorf("delete project: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
