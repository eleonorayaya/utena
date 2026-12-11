package roster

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
	ErrWorkspaceNotFound = apperror.New(apperror.NotFound, "workspace is not on the utena server")
	ErrWorkspaceExists   = apperror.New(apperror.Conflict, "workspace already exists")
	ErrAgentNotFound     = apperror.New(apperror.NotFound, "agent is not on the utena server")
	ErrAgentExists       = apperror.New(apperror.Conflict, "agent already exists")
	ErrSessionHeld       = apperror.New(apperror.Conflict, "another agent holds that session id")
	ErrHoldsGoals        = apperror.New(apperror.Conflict, "workspace has goals given to it")
)

type Store struct {
	db *database.DB
}

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) CreateWorkspace(ctx context.Context, w *model.Workspace) error {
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

func (s *Store) GetWorkspace(ctx context.Context, name string) (model.Workspace, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var w model.Workspace
	err := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Take(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Workspace{}, ErrWorkspaceNotFound
	}
	if err != nil {
		return model.Workspace{}, fmt.Errorf("get workspace: %w", err)
	}
	return w, nil
}

func (s *Store) ListWorkspaces(ctx context.Context) ([]model.Workspace, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.Workspace
	if err := s.db.Gorm().WithContext(ctx).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteWorkspace(ctx context.Context, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Delete(&model.Workspace{})
	if database.IsRestrictViolation(res.Error) {
		return ErrHoldsGoals
	}
	if res.Error != nil {
		return fmt.Errorf("delete workspace: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrWorkspaceNotFound
	}
	return nil
}

func (s *Store) WorkspacesByIDs(ctx context.Context, ids []string) ([]model.Workspace, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.Workspace
	if err := s.db.Gorm().WithContext(ctx).Where("id IN ?", ids).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list workspaces by id: %w", err)
	}
	return out, nil
}

func (s *Store) CreateAgent(ctx context.Context, a *model.Agent, tags []string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(a).Error; err != nil {
			return err
		}
		for _, tag := range tags {
			if err := tx.Create(&model.AgentTag{AgentID: a.ID, Tag: tag}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if database.IsDuplicate(err) {
		if a.SessionID != "" {
			if _, held := s.AgentBySession(ctx, a.SessionID); held == nil {
				return ErrSessionHeld
			}
		}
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

func (s *Store) ListAgents(ctx context.Context, workspaceID string) ([]model.Agent, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.Agent
	if err := s.db.Gorm().WithContext(ctx).Where("workspace_id = ?", workspaceID).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list agents: %w", err)
	}
	return out, nil
}

func (s *Store) AgentTags(ctx context.Context, agentIDs []string) ([]model.AgentTag, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []model.AgentTag
	if err := s.db.Gorm().WithContext(ctx).Where("agent_id IN ?", agentIDs).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list agent tags: %w", err)
	}
	return out, nil
}

// AgentBySession is the agent that holds the session id, or ErrAgentNotFound.
func (s *Store) AgentBySession(ctx context.Context, session string) (model.Agent, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var a model.Agent
	err := s.db.Gorm().WithContext(ctx).Where("session_id = ?", session).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Agent{}, ErrAgentNotFound
	}
	if err != nil {
		return model.Agent{}, fmt.Errorf("get agent by session: %w", err)
	}
	return a, nil
}

func (s *Store) CountWithoutSession(ctx context.Context) (int64, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var n int64
	if err := s.db.Gorm().WithContext(ctx).Model(&model.Agent{}).Where("session_id = ''").Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count agents without a session: %w", err)
	}
	return n, nil
}

func (s *Store) GetAgent(ctx context.Context, workspaceID, name string) (model.Agent, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var a model.Agent
	err := s.db.Gorm().WithContext(ctx).Where("workspace_id = ? AND name = ?", workspaceID, name).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Agent{}, ErrAgentNotFound
	}
	if err != nil {
		return model.Agent{}, fmt.Errorf("get agent: %w", err)
	}
	return a, nil
}

// SetSession replaces the agent's session id. A session id another agent holds is ErrSessionHeld.
func (s *Store) SetSession(ctx context.Context, workspaceID, name, session string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Model(&model.Agent{}).Where("workspace_id = ? AND name = ?", workspaceID, name).Update("session_id", session)
	if database.IsDuplicate(res.Error) {
		return ErrSessionHeld
	}
	if res.Error != nil {
		return fmt.Errorf("set agent session: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrAgentNotFound
	}
	return nil
}

func (s *Store) DeleteAgent(ctx context.Context, workspaceID, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("workspace_id = ? AND name = ?", workspaceID, name).Delete(&model.Agent{})
	if res.Error != nil {
		return fmt.Errorf("delete agent: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrAgentNotFound
	}
	return nil
}
