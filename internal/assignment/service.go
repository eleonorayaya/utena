package assignment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/work"
)

type Assignments interface {
	Assign(ctx context.Context, a model.Assignment) error
	Delete(ctx context.Context, workspaceID, hostID, goal string) error
	ByWorkspace(ctx context.Context, workspaceID string) ([]model.Assignment, error)
	Holder(ctx context.Context, hostID, goal string) (model.Assignment, error)
	SetProject(ctx context.Context, hostID, goal, projectID string) error
	ByGoal(ctx context.Context, goal string) (model.Assignment, error)
	SetProjectOfGoal(ctx context.Context, goal, projectID string) error
}

type Roster interface {
	ListWorkspaces(ctx context.Context) ([]api.Workspace, error)
	ListAgents(ctx context.Context, workspace string) ([]api.Agent, error)
	CheckToken(ctx context.Context, workspace, agent, presented string) (identity.Outcome, error)
	Find(ctx context.Context, name string) (model.Workspace, error)
	ByIDs(ctx context.Context, ids []string) (map[string]model.Workspace, error)
}

var _ Roster = (*roster.Service)(nil)

type Projects interface {
	Named(ctx context.Context, name string) (model.Project, error)
	ByIDs(ctx context.Context, ids []string) (map[string]model.Project, error)
	Find(ctx context.Context, host model.Host, name string) (model.Project, error)
}

type People interface {
	Seen(ctx context.Context, name, subject string) error
	Known(ctx context.Context, name string) (bool, error)
}

var (
	_ Projects = (*project.Service)(nil)
	_ People   = (*person.Service)(nil)
)

type Service struct {
	store    Assignments
	hosts    *host.Service
	roster   Roster
	projects Projects
	work     *work.Client
	people   People
	grants   grant.Grants
	checker  *grant.Checker
	logger   *slog.Logger
	tokens   identity.Mode
	// artifacts lists an item's artifacts for work show's linked items; nil leaves them out.
	artifacts ArtifactLister
}

// ArtifactLister is what the artifact service gives the work show reply.
type ArtifactLister interface {
	List(ctx context.Context, item string) ([]api.Artifact, error)
}

func (s *Service) WithArtifacts(a ArtifactLister) *Service {
	s.artifacts = a
	return s
}

func NewService(store Assignments, hosts *host.Service, rosters Roster, projects Projects, work *work.Client, people People, grants grant.Grants, checker *grant.Checker) *Service {
	return &Service{store: store, hosts: hosts, roster: rosters, projects: projects, work: work, people: people, grants: grants, checker: checker, logger: slog.Default()}
}

// WithAgentTokens sets what a call naming an agent does when its token is not ok.
func (s *Service) WithAgentTokens(mode identity.Mode) *Service {
	s.tokens = mode
	return s
}

func checkGoal(id string) error {
	if err := api.ValidateItemID(id); err != nil {
		return apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	return nil
}

func (s *Service) hostOf(ctx context.Context, w model.Workspace) (model.Host, error) {
	hosts, err := s.hosts.ByIDs(ctx, []string{w.HostID})
	if err != nil {
		return model.Host{}, err
	}
	h, ok := hosts[w.HostID]
	if !ok {
		return model.Host{}, fmt.Errorf("workspace %s has no host row", w.Name)
	}
	return h, nil
}

func (s *Service) Assign(ctx context.Context, workspace, goal, projectName string) error {
	if err := checkGoal(goal); err != nil {
		return err
	}
	w, err := s.roster.Find(ctx, workspace)
	if err != nil {
		return err
	}
	h, err := s.hostOf(ctx, w)
	if err != nil {
		return err
	}
	p, err := s.projects.Named(ctx, projectName)
	if err != nil {
		return err
	}
	err = s.store.Assign(ctx, model.Assignment{HostID: h.ID, WorkspaceID: w.ID, ProjectID: p.ID, Goal: goal})
	var held *HeldError
	if errors.As(err, &held) {
		return s.heldBy(ctx, goal, held.WorkspaceID)
	}
	return err
}

func (s *Service) heldBy(ctx context.Context, goal, workspaceID string) error {
	names, err := s.roster.ByIDs(ctx, []string{workspaceID})
	if err != nil {
		return err
	}
	name := workspaceID
	if w, ok := names[workspaceID]; ok {
		name = w.Name
	}
	return apperror.New(apperror.Conflict, fmt.Sprintf("goal %s is held by workspace %s", goal, name))
}

func (s *Service) Release(ctx context.Context, workspace, goal string) error {
	if err := checkGoal(goal); err != nil {
		return err
	}
	w, err := s.roster.Find(ctx, workspace)
	if err != nil {
		return err
	}
	err = s.store.Delete(ctx, w.ID, w.HostID, goal)
	if errors.Is(err, ErrNotFound) {
		return apperror.New(apperror.NotFound, fmt.Sprintf("goal %s is not given to workspace %s", goal, workspace))
	}
	return err
}

func (s *Service) List(ctx context.Context, workspace string) ([]api.Goal, error) {
	w, err := s.roster.Find(ctx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ByWorkspace(ctx, w.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, a := range rows {
		ids[i] = a.ProjectID
	}
	projects, err := s.projects.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]api.Goal, 0, len(rows))
	for _, a := range rows {
		p, ok := projects[a.ProjectID]
		if !ok {
			return nil, fmt.Errorf("goal %s has no project row", a.Goal)
		}
		out = append(out, api.Goal{ID: a.Goal, Project: p.Name})
	}
	slices.SortFunc(out, func(a, b api.Goal) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (s *Service) Holder(ctx context.Context, hostName, goal string) (api.GoalHolder, error) {
	if err := checkGoal(goal); err != nil {
		return api.GoalHolder{}, err
	}
	h, err := s.hosts.Lookup(ctx, hostName)
	if err != nil {
		return api.GoalHolder{}, err
	}
	a, err := s.store.Holder(ctx, h.ID, goal)
	if errors.Is(err, ErrNotFound) {
		return api.GoalHolder{}, apperror.New(apperror.NotFound, fmt.Sprintf("goal %s is not given to a workspace", goal))
	}
	if err != nil {
		return api.GoalHolder{}, err
	}
	projects, err := s.projects.ByIDs(ctx, []string{a.ProjectID})
	if err != nil {
		return api.GoalHolder{}, err
	}
	workspaces, err := s.roster.ByIDs(ctx, []string{a.WorkspaceID})
	if err != nil {
		return api.GoalHolder{}, err
	}
	p, pok := projects[a.ProjectID]
	w, wok := workspaces[a.WorkspaceID]
	if !pok || !wok {
		return api.GoalHolder{}, fmt.Errorf("goal %s has no project or workspace row", goal)
	}
	return api.GoalHolder{ID: goal, Project: p.Name, Workspace: w.Name}, nil
}

func (s *Service) SetProject(ctx context.Context, hostName, goal, projectName string) error {
	if err := checkGoal(goal); err != nil {
		return err
	}
	h, err := s.hosts.Lookup(ctx, hostName)
	if err != nil {
		return err
	}
	p, err := s.projects.Find(ctx, h, projectName)
	if err != nil {
		return err
	}
	return s.store.SetProject(ctx, h.ID, goal, p.ID)
}

// WithLogger sets where permission lookups that fail in log mode are reported.
func (s *Service) WithLogger(l *slog.Logger) *Service { s.logger = l; return s }
