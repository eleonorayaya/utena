package assignment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/work"
)

type Service struct {
	store    *Store
	hosts    *host.Service
	roster   *roster.Service
	projects *project.Service
	work     *work.Client
}

func NewService(store *Store, hosts *host.Service, rosters *roster.Service, projects *project.Service, work *work.Client) *Service {
	return &Service{store: store, hosts: hosts, roster: rosters, projects: projects, work: work}
}

func checkPiece(id string) error {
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

func (s *Service) Assign(ctx context.Context, workspace, piece, projectName string) error {
	if err := checkPiece(piece); err != nil {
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
	err = s.store.Assign(ctx, model.Assignment{HostID: h.ID, WorkspaceID: w.ID, ProjectID: p.ID, Piece: piece})
	var held *HeldError
	if errors.As(err, &held) {
		return s.heldBy(ctx, piece, held.WorkspaceID)
	}
	return err
}

func (s *Service) heldBy(ctx context.Context, piece, workspaceID string) error {
	names, err := s.roster.ByIDs(ctx, []string{workspaceID})
	if err != nil {
		return err
	}
	name := workspaceID
	if w, ok := names[workspaceID]; ok {
		name = w.Name
	}
	return apperror.New(apperror.Conflict, fmt.Sprintf("piece %s is held by workspace %s", piece, name))
}

func (s *Service) Release(ctx context.Context, workspace, piece string) error {
	if err := checkPiece(piece); err != nil {
		return err
	}
	w, err := s.roster.Find(ctx, workspace)
	if err != nil {
		return err
	}
	err = s.store.Delete(ctx, w.ID, w.HostID, piece)
	if errors.Is(err, ErrNotFound) {
		return apperror.New(apperror.NotFound, fmt.Sprintf("piece %s is not given to workspace %s", piece, workspace))
	}
	return err
}

func (s *Service) List(ctx context.Context, workspace string) ([]api.Piece, error) {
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
	out := make([]api.Piece, 0, len(rows))
	for _, a := range rows {
		p, ok := projects[a.ProjectID]
		if !ok {
			return nil, fmt.Errorf("piece %s has no project row", a.Piece)
		}
		out = append(out, api.Piece{ID: a.Piece, Project: p.Name})
	}
	slices.SortFunc(out, func(a, b api.Piece) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (s *Service) Holder(ctx context.Context, hostName, piece string) (api.PieceHolder, error) {
	if err := checkPiece(piece); err != nil {
		return api.PieceHolder{}, err
	}
	h, err := s.hosts.Lookup(ctx, hostName)
	if err != nil {
		return api.PieceHolder{}, err
	}
	a, err := s.store.Holder(ctx, h.ID, piece)
	if errors.Is(err, ErrNotFound) {
		return api.PieceHolder{}, apperror.New(apperror.NotFound, fmt.Sprintf("piece %s is not given to a workspace", piece))
	}
	if err != nil {
		return api.PieceHolder{}, err
	}
	projects, err := s.projects.ByIDs(ctx, []string{a.ProjectID})
	if err != nil {
		return api.PieceHolder{}, err
	}
	workspaces, err := s.roster.ByIDs(ctx, []string{a.WorkspaceID})
	if err != nil {
		return api.PieceHolder{}, err
	}
	p, pok := projects[a.ProjectID]
	w, wok := workspaces[a.WorkspaceID]
	if !pok || !wok {
		return api.PieceHolder{}, fmt.Errorf("piece %s has no project or workspace row", piece)
	}
	return api.PieceHolder{ID: piece, Project: p.Name, Workspace: w.Name}, nil
}

func (s *Service) SetProject(ctx context.Context, hostName, piece, projectName string) error {
	if err := checkPiece(piece); err != nil {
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
	return s.store.SetProject(ctx, h.ID, piece, p.ID)
}
