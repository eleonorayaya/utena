package roster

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
	ErrWorkspaceNotFound = apperror.New(apperror.NotFound, "workspace is not in the record")
	ErrWorkspaceExists   = apperror.New(apperror.Conflict, "workspace already exists")
	ErrAgentNotFound     = apperror.New(apperror.NotFound, "agent is not in the record")
	ErrAgentExists       = apperror.New(apperror.Conflict, "agent already exists")
	ErrHoldsPieces       = apperror.New(apperror.Conflict, "workspace has pieces given to it")
)

type Store struct {
	db *database.DB
}

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) CreateWorkspace(ctx context.Context, w *record.Workspace) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Create(w).Error
	if database.IsDuplicate(err) {
		return ErrWorkspaceExists
	}
	if err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}
	return nil
}

func (s *Store) GetWorkspace(ctx context.Context, name string) (record.Workspace, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var w record.Workspace
	err := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Take(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record.Workspace{}, ErrWorkspaceNotFound
	}
	if err != nil {
		return record.Workspace{}, fmt.Errorf("get workspace: %w", err)
	}
	return w, nil
}

func (s *Store) ListWorkspaces(ctx context.Context) ([]record.Workspace, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.Workspace
	if err := s.db.Gorm().WithContext(ctx).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteWorkspace(ctx context.Context, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Delete(&record.Workspace{})
	if database.IsRestrictViolation(res.Error) {
		return ErrHoldsPieces
	}
	if res.Error != nil {
		return fmt.Errorf("delete workspace: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrWorkspaceNotFound
	}
	return nil
}

func (s *Store) WorkspacesByIDs(ctx context.Context, ids []string) ([]record.Workspace, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.Workspace
	if err := s.db.Gorm().WithContext(ctx).Where("id IN ?", ids).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list workspaces by id: %w", err)
	}
	return out, nil
}

func (s *Store) CreateAgent(ctx context.Context, a *record.Agent, tags []string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(a).Error; err != nil {
			return err
		}
		for _, tag := range tags {
			if err := tx.Create(&record.AgentTag{AgentID: a.ID, Tag: tag}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if database.IsDuplicate(err) {
		return ErrAgentExists
	}
	if database.IsRestrictViolation(err) {
		return ErrWorkspaceNotFound
	}
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}
	return nil
}

func (s *Store) ListAgents(ctx context.Context, workspaceID string) ([]record.Agent, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.Agent
	if err := s.db.Gorm().WithContext(ctx).Where("workspace_id = ?", workspaceID).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list agents: %w", err)
	}
	return out, nil
}

func (s *Store) AgentTags(ctx context.Context, agentIDs []string) ([]record.AgentTag, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []record.AgentTag
	if err := s.db.Gorm().WithContext(ctx).Where("agent_id IN ?", agentIDs).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list agent tags: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteAgent(ctx context.Context, workspaceID, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("workspace_id = ? AND name = ?", workspaceID, name).Delete(&record.Agent{})
	if res.Error != nil {
		return fmt.Errorf("delete agent: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrAgentNotFound
	}
	return nil
}
