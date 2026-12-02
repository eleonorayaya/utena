package assignment

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/record"
)

var ErrNotFound = apperror.New(apperror.NotFound, "piece is not given to a workspace")

type HeldError struct{ WorkspaceID string }

func (e *HeldError) Error() string { return "piece is held by another workspace" }

type Store struct {
	db *database.DB
}

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) Assign(ctx context.Context, a record.Assignment) error {
	var err error
	for range 2 {
		err = s.assignOnce(ctx, a)
		if !database.IsDuplicate(err) {
			break
		}
	}
	if database.IsDuplicate(err) {
		cur, herr := s.Holder(ctx, a.HostID, a.Piece)
		if herr != nil {
			return fmt.Errorf("assign piece: %w", err)
		}
		return &HeldError{WorkspaceID: cur.WorkspaceID}
	}
	return err
}

func (s *Store) assignOnce(ctx context.Context, a record.Assignment) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur record.Assignment
		err := tx.Where("host_id = ? AND piece = ?", a.HostID, a.Piece).Take(&cur).Error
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
		return tx.Model(&record.Assignment{}).Where("id = ?", cur.ID).Update("project_id", a.ProjectID).Error
	})
	var held *HeldError
	if errors.As(err, &held) || database.IsDuplicate(err) {
		return err
	}
	if err != nil {
		return fmt.Errorf("assign piece: %w", err)
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, workspaceID, hostID, piece string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("workspace_id = ? AND host_id = ? AND piece = ?", workspaceID, hostID, piece).Delete(&record.Assignment{})
	if res.Error != nil {
		return fmt.Errorf("release piece: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ByWorkspace(ctx context.Context, workspaceID string) ([]record.Assignment, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.Assignment
	if err := s.db.Gorm().WithContext(ctx).Where("workspace_id = ?", workspaceID).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list pieces: %w", err)
	}
	return out, nil
}

func (s *Store) Holder(ctx context.Context, hostID, piece string) (record.Assignment, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var a record.Assignment
	err := s.db.Gorm().WithContext(ctx).Where("host_id = ? AND piece = ?", hostID, piece).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record.Assignment{}, ErrNotFound
	}
	if err != nil {
		return record.Assignment{}, fmt.Errorf("get holder: %w", err)
	}
	return a, nil
}

func (s *Store) SetProject(ctx context.Context, hostID, piece, projectID string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Model(&record.Assignment{}).Where("host_id = ? AND piece = ?", hostID, piece).Update("project_id", projectID).Error
	if err != nil {
		return fmt.Errorf("change piece project: %w", err)
	}
	return nil
}
