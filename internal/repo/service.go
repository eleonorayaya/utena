package repo

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/record"
)

var (
	namePattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	workspacePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	scpPattern       = regexp.MustCompile(`^[^/:@\s]+@[^/:\s]+:(.*)$`)
)

type Service struct {
	repos     *Store
	checkouts *CheckoutStore
}

func NewService(repos *Store, checkouts *CheckoutStore) *Service {
	return &Service{repos: repos, checkouts: checkouts}
}

func invalid(format string, args ...any) error {
	return apperror.New(apperror.Invalid, fmt.Sprintf(format, args...))
}

func validName(name string) bool {
	return namePattern.MatchString(name) && !strings.Contains(name, "..") && name != "docs"
}

func validURL(u string) bool {
	if strings.HasPrefix(u, "-") {
		return false
	}
	for _, r := range u {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return strings.Contains(u, "://") || strings.HasPrefix(u, "/") || scpPattern.MatchString(u)
}

func validWorkspace(workspace string) error {
	if !workspacePattern.MatchString(workspace) {
		return invalid("workspace %q must match %s", workspace, workspacePattern)
	}
	return nil
}

func toAPI(r *record.Repo) api.Repo { return api.Repo{Name: r.Name, URL: r.URL} }

func (s *Service) Add(ctx context.Context, name, url string) (api.Repo, error) {
	if !validName(name) {
		return api.Repo{}, invalid("NAME %q must match %s, with no .. and not docs", name, namePattern)
	}
	if !validURL(url) {
		return api.Repo{}, invalid("URL %q must contain ://, or be user@host:path or an absolute path, with no leading - and no whitespace or control characters", url)
	}
	r := &record.Repo{Name: name, URL: url}
	if err := s.repos.Create(ctx, r); err != nil {
		if errors.Is(err, ErrExists) {
			return api.Repo{}, apperror.New(apperror.Conflict, fmt.Sprintf("repo %s already exists", name))
		}
		return api.Repo{}, err
	}
	return toAPI(r), nil
}

func (s *Service) List(ctx context.Context) ([]api.Repo, error) {
	repos, err := s.repos.List(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	out := make([]api.Repo, len(repos))
	for i := range repos {
		out[i] = toAPI(&repos[i])
	}
	return out, nil
}

func notKnown(name string) error {
	return apperror.New(apperror.NotFound, fmt.Sprintf("repo %s is not known", name))
}

func (s *Service) Remove(ctx context.Context, name string) error {
	err := s.repos.Delete(ctx, name)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return notKnown(name)
	case !errors.Is(err, ErrInUse):
		return err
	}
	r, err := s.repos.Get(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return notKnown(name)
	}
	if err != nil {
		return err
	}
	checkouts, err := s.checkouts.ListByRepo(ctx, r.ID)
	if err != nil {
		return err
	}
	if len(checkouts) == 0 {
		return apperror.New(apperror.Conflict, fmt.Sprintf("repo %s is used by a project", name))
	}
	names := make([]string, len(checkouts))
	for i, c := range checkouts {
		names[i] = c.Workspace
	}
	sort.Strings(names)
	return apperror.New(apperror.Conflict, fmt.Sprintf("repo %s is used by workspaces: %s", name, strings.Join(names, ", ")))
}

func (s *Service) ByNames(ctx context.Context, names []string) (map[string]record.Repo, error) {
	rows, err := s.repos.ByNames(ctx, names)
	if err != nil {
		return nil, err
	}
	out := make(map[string]record.Repo, len(rows))
	for _, r := range rows {
		out[r.Name] = r
	}
	for _, name := range names {
		if _, ok := out[name]; !ok {
			return nil, notKnown(name)
		}
	}
	return out, nil
}

func (s *Service) ByIDs(ctx context.Context, ids []string) (map[string]record.Repo, error) {
	rows, err := s.repos.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]record.Repo, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

func (s *Service) RecordCheckout(ctx context.Context, workspace, name string) (api.Repo, error) {
	if err := validWorkspace(workspace); err != nil {
		return api.Repo{}, err
	}
	r, err := s.repos.Get(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return api.Repo{}, notKnown(name)
	}
	if err != nil {
		return api.Repo{}, err
	}
	if err := s.checkouts.Upsert(ctx, workspace, r.ID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return api.Repo{}, notKnown(name)
		}
		return api.Repo{}, err
	}
	return toAPI(r), nil
}

func (s *Service) ClearCheckouts(ctx context.Context, workspace string) error {
	if err := validWorkspace(workspace); err != nil {
		return err
	}
	return s.checkouts.DeleteByWorkspace(ctx, workspace)
}
