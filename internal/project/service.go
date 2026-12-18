package project

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/work"
)

type Service struct {
	store  *Store
	hosts  *host.Service
	repos  *repo.Service
	work   *work.Client
	grants *grant.Store
}

func NewService(store *Store, hosts *host.Service, repos *repo.Service, work *work.Client, grants *grant.Store) *Service {
	return &Service{store: store, hosts: hosts, repos: repos, work: work, grants: grants}
}

func (s *Service) Create(ctx context.Context, creator, hostName, name, prefix, base string, repoNames []string) (api.Project, error) {
	if base != "" && !api.ValidRef(base) {
		return api.Project{}, apperror.New(apperror.Invalid, fmt.Sprintf("BASE %q is not a branch name", base))
	}
	if err := api.ValidateProjectName(name); err != nil {
		return api.Project{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	prefix, err := s.resolvePrefix(ctx, name, prefix)
	if err != nil {
		return api.Project{}, err
	}
	h, err := s.hosts.Lookup(ctx, hostName)
	if errors.Is(err, host.ErrNotFound) {
		return api.Project{}, apperror.New(apperror.Invalid, fmt.Sprintf("host %s is not on the utena server", hostName))
	}
	if err != nil {
		return api.Project{}, err
	}
	other, err := s.store.ByName(ctx, name)
	if err == nil && other.HostID != h.ID {
		return api.Project{}, apperror.New(apperror.Conflict, fmt.Sprintf("project %s already exists on another host", name))
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return api.Project{}, err
	}
	names := slices.Clone(repoNames)
	slices.Sort(names)
	names = slices.Compact(names)
	found, err := s.repos.ByNames(ctx, names)
	if err != nil {
		return api.Project{}, err
	}
	ids := make([]string, len(names))
	for i, n := range names {
		ids[i] = found[n].ID
	}
	p := &model.Project{Name: name, Prefix: prefix, Base: base, HostID: h.ID}
	if err := s.store.Create(ctx, p, ids); err != nil {
		if errors.Is(err, ErrExists) {
			if owner, perr := s.store.ByPrefix(ctx, prefix); perr == nil && owner.Name != name {
				return api.Project{}, apperror.New(apperror.Conflict, fmt.Sprintf("prefix %s is already used by another project", prefix))
			}
			return api.Project{}, apperror.New(apperror.Conflict, fmt.Sprintf("project %s already exists on host %s", name, hostName))
		}
		return api.Project{}, err
	}
	if err := s.grants.ProjectCreated(ctx, creator, name); err != nil {
		return api.Project{}, err
	}
	return api.Project{Name: name, Prefix: prefix, Host: hostName, Repos: names, Base: base}, nil
}

// Edit changes the fields of a project that req sets, and lists the project as it is after.
func (s *Service) Edit(ctx context.Context, hostName, name string, req api.EditProjectRequest) (api.Project, error) {
	h, err := s.hosts.Lookup(ctx, hostName)
	if err != nil {
		return api.Project{}, err
	}
	if req.Base != nil {
		if *req.Base != "" && !api.ValidRef(*req.Base) {
			return api.Project{}, apperror.New(apperror.Invalid, fmt.Sprintf("BASE %q is not a branch name", *req.Base))
		}
		err := s.store.SetBase(ctx, h.ID, name, *req.Base)
		if errors.Is(err, ErrNotFound) {
			return api.Project{}, apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known on host %s", name, hostName))
		}
		if err != nil {
			return api.Project{}, err
		}
	}
	projects, err := s.list(ctx, hostName)
	if err != nil {
		return api.Project{}, err
	}
	i := slices.IndexFunc(projects, func(p api.Project) bool { return p.Name == name })
	if i < 0 {
		return api.Project{}, apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known on host %s", name, hostName))
	}
	return projects[i], nil
}

// fallbackPrefix gives a project whose name is not a valid prefix one that is: the one it has
// already, else an unused one.
func (s *Service) fallbackPrefix(ctx context.Context, name string) (string, error) {
	if p, err := s.store.ByName(ctx, name); err == nil && p.Prefix != "" {
		return p.Prefix, nil
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	var failed error
	prefix := api.FallbackProjectPrefix(name, func(p string) bool {
		if p == api.UtenaProjectPrefix {
			return true
		}
		_, err := s.store.ByPrefix(ctx, p)
		if err != nil && !errors.Is(err, ErrNotFound) {
			failed = err
		}
		return err == nil
	})
	return prefix, failed
}

func (s *Service) resolvePrefix(ctx context.Context, name, prefix string) (string, error) {
	derived := prefix == ""
	if derived {
		prefix = api.DefaultProjectPrefix(name)
		if err := api.ValidateProjectPrefix(prefix); err != nil {
			return s.fallbackPrefix(ctx, name)
		}
	} else if err := api.ValidateProjectPrefix(prefix); err != nil {
		return "", apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	if prefix == api.UtenaProjectPrefix && name != api.UtenaProjectName {
		if derived {
			return s.fallbackPrefix(ctx, name)
		}
		return "", apperror.New(apperror.Conflict, fmt.Sprintf("prefix %s is reserved for project %s", prefix, api.UtenaProjectName))
	}
	owner, err := s.store.ByPrefix(ctx, prefix)
	if errors.Is(err, ErrNotFound) {
		return prefix, nil
	}
	if err != nil {
		return "", err
	}
	if owner.Name != name {
		if derived {
			return s.fallbackPrefix(ctx, name)
		}
		return "", apperror.New(apperror.Conflict, fmt.Sprintf("prefix %s is already used by project %s", prefix, owner.Name))
	}
	return prefix, nil
}

func (s *Service) List(ctx context.Context, hostName string, counts bool) (api.ProjectListResponse, error) {
	projects, err := s.list(ctx, hostName)
	if err != nil {
		return api.ProjectListResponse{}, err
	}
	out := api.ProjectListResponse{Projects: projects}
	if !counts {
		return out, nil
	}
	names := make([]string, len(projects))
	for i, p := range projects {
		names[i] = p.Name
	}
	tallies, err := s.work.Tally(ctx, names)
	if err != nil {
		out.WorkError = work.Message(err)
		return out, nil
	}
	for i := range tallies {
		projects[i].Open, projects[i].Ready, projects[i].Blocked = &tallies[i].Open, &tallies[i].Ready, &tallies[i].Blocked
	}
	return out, nil
}

func (s *Service) list(ctx context.Context, hostName string) ([]api.Project, error) {
	h, err := s.hosts.Lookup(ctx, hostName)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListByHost(ctx, h.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, p := range rows {
		ids[i] = p.ID
	}
	links, err := s.store.Links(ctx, ids)
	if err != nil {
		return nil, err
	}
	repoIDs := make([]string, len(links))
	for i, l := range links {
		repoIDs[i] = l.RepoID
	}
	repos, err := s.repos.ByIDs(ctx, repoIDs)
	if err != nil {
		return nil, err
	}
	byProject := map[string][]string{}
	for _, l := range links {
		r, ok := repos[l.RepoID]
		if !ok {
			return nil, fmt.Errorf("project link %s has no repo row", l.ID)
		}
		byProject[l.ProjectID] = append(byProject[l.ProjectID], r.Name)
	}
	out := make([]api.Project, 0, len(rows))
	for _, p := range rows {
		names := byProject[p.ID]
		if names == nil {
			names = []string{}
		}
		slices.Sort(names)
		out = append(out, api.Project{Name: p.Name, Prefix: p.Prefix, Host: hostName, Repos: names, Base: p.Base})
	}
	slices.SortFunc(out, func(a, b api.Project) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		}
		return 0
	})
	return out, nil
}

func (s *Service) Remove(ctx context.Context, hostName, name string) error {
	h, err := s.hosts.Lookup(ctx, hostName)
	if err != nil {
		return err
	}
	if _, err := s.store.Get(ctx, h.ID, name); errors.Is(err, ErrNotFound) {
		return apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known on host %s", name, hostName))
	} else if err != nil {
		return err
	}
	live, err := s.work.LiveItems(ctx, name)
	if err != nil {
		return apperror.Wrap(apperror.Unavailable, fmt.Sprintf("cannot check the work of project %s: %v; nothing removed", name, work.Message(err)), err)
	}
	if live > 0 {
		return apperror.New(apperror.Conflict, fmt.Sprintf("project %s still has %d open items", name, live))
	}
	err = s.store.Delete(ctx, h.ID, name)
	if errors.Is(err, ErrNotFound) {
		return apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known on host %s", name, hostName))
	}
	if errors.Is(err, ErrHasGoals) {
		return apperror.New(apperror.Conflict, fmt.Sprintf("project %s has goals given to workspaces; release them with work release", name))
	}
	return err
}

func (s *Service) Find(ctx context.Context, host model.Host, name string) (model.Project, error) {
	if err := api.ValidateProjectName(name); err != nil {
		return model.Project{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	p, err := s.store.Get(ctx, host.ID, name)
	if errors.Is(err, ErrNotFound) {
		return model.Project{}, apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known on host %s", name, host.Name))
	}
	return p, err
}

func (s *Service) ByIDs(ctx context.Context, ids []string) (map[string]model.Project, error) {
	rows, err := s.store.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.Project, len(rows))
	for _, p := range rows {
		out[p.ID] = p
	}
	return out, nil
}

func (s *Service) Named(ctx context.Context, name string) (model.Project, error) {
	if err := api.ValidateProjectName(name); err != nil {
		return model.Project{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	p, err := s.store.ByName(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return model.Project{}, apperror.New(apperror.NotFound, fmt.Sprintf("project %s is not known", name))
	}
	return p, err
}
