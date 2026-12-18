package assignment

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
)

var ErrNotFound = apperror.New(apperror.NotFound, "goal is not given to a workspace")

type HeldError struct{ WorkspaceID string }

func (e *HeldError) Error() string { return "goal is held by another workspace" }

type Store struct {
	db *database.DB
}

var _ Assignments = (*Store)(nil)

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) Assign(ctx context.Context, a model.Assignment) error {
	var err error
	for range 2 {
		err = s.assignOnce(ctx, a)
		if !database.IsDuplicate(err) {
			break
		}
	}
	if database.IsDuplicate(err) {
		cur, herr := s.Holder(ctx, a.HostID, a.Goal)
		if herr != nil {
			return fmt.Errorf("assign goal: %w", err)
		}
		return &HeldError{WorkspaceID: cur.WorkspaceID}
	}
	return err
}

func (s *Store) assignOnce(ctx context.Context, a model.Assignment) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur model.Assignment
		err := tx.Where("host_id = ? AND goal = ?", a.HostID, a.Goal).Take(&cur).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&a).Error
		}
		if err != nil {
			return err
		}
		if cur.WorkspaceID != a.WorkspaceID {
			return &HeldError{WorkspaceID: cur.WorkspaceID}
		}
		if cur.ProjectID == a.ProjectID {
			return nil
		}
		return tx.Model(&model.Assignment{}).Where("id = ?", cur.ID).Update("project_id", a.ProjectID).Error
	})
	var held *HeldError
	if errors.As(err, &held) || database.IsDuplicate(err) {
		return err
	}
	if err != nil {
		return fmt.Errorf("assign goal: %w", err)
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, workspaceID, hostID, goal string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("workspace_id = ? AND host_id = ? AND goal = ?", workspaceID, hostID, goal).Delete(&model.Assignment{})
	if res.Error != nil {
		return fmt.Errorf("release goal: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ByWorkspace(ctx context.Context, workspaceID string) ([]model.Assignment, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.Assignment
	if err := s.db.Gorm().WithContext(ctx).Where("workspace_id = ?", workspaceID).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list goals: %w", err)
	}
	return out, nil
}

func (s *Store) Holder(ctx context.Context, hostID, goal string) (model.Assignment, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var a model.Assignment
	err := s.db.Gorm().WithContext(ctx).Where("host_id = ? AND goal = ?", hostID, goal).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Assignment{}, ErrNotFound
	}
	if err != nil {
		return model.Assignment{}, fmt.Errorf("get holder: %w", err)
	}
	return a, nil
}

func (s *Store) SetProject(ctx context.Context, hostID, goal, projectID string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Model(&model.Assignment{}).Where("host_id = ? AND goal = ?", hostID, goal).Update("project_id", projectID).Error
	if err != nil {
		return fmt.Errorf("change goal project: %w", err)
	}
	return nil
}

func (s *Store) ByGoal(ctx context.Context, goal string) (model.Assignment, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var a model.Assignment
	err := s.db.Gorm().WithContext(ctx).Where("goal = ?", goal).Order("created_at, id").Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Assignment{}, ErrNotFound
	}
	if err != nil {
		return model.Assignment{}, fmt.Errorf("get holder: %w", err)
	}
	return a, nil
}

func (s *Store) SetProjectOfGoal(ctx context.Context, goal, projectID string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Model(&model.Assignment{}).Where("goal = ?", goal).Update("project_id", projectID).Error
	if err != nil {
		return fmt.Errorf("change goal project: %w", err)
	}
	return nil
}
