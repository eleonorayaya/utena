package grant

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/roster"
)

const (
	me = "me"

	resourceWork  = "work"
	actionCreate  = "create"
	actionApprove = "approve"
)

var actions = map[string][]string{
	"projects":   {"create", "manage", "delete"},
	"repos":      {"create", "manage", "delete", "use"},
	"hosts":      {"create", "manage", "delete", "use"},
	"workspaces": {"create", "manage", "delete"},
	"agents":     {"create", "manage", "delete"},
	resourceWork: {"create", "manage", "work", "approve"},
	"artifacts":  {"delete"},
}

var onlyAll = []string{"projects", "repos", "hosts", "workspaces"}

// ProjectsOf names the projects of work item id, for the grants that cover it by project.
type ProjectsOf func(ctx context.Context, id string) ([]string, error)

type Service struct {
	projects ProjectsOf
	store    *Store
	roster   *roster.Service
	now      func() time.Time
}

func NewService(store *Store, rosters *roster.Service, now func() time.Time) *Service {
	return &Service{store: store, roster: rosters, now: now}
}

// WithProjects lets grant new see that a grant on a project covers an item in it.
func (s *Service) WithProjects(p ProjectsOf) *Service { s.projects = p; return s }

func invalid(format string, args ...any) error {
	return apperror.New(apperror.Invalid, fmt.Sprintf(format, args...))
}

type spec struct{ resource, scope, action string }

func (s spec) String() string { return s.resource + ":" + s.scope + ":" + s.action }

func parseSpec(text string) (spec, error) {
	parts := strings.Split(text, ":")
	if len(parts) != 3 {
		return spec{}, invalid("GRANT %q must be RESOURCE:SCOPE:ACTION", text)
	}
	g := spec{resource: parts[0], scope: parts[1], action: parts[2]}
	valid, ok := actions[g.resource]
	if !ok {
		return spec{}, invalid("GRANT %q: unknown resource %q", text, g.resource)
	}
	if !slices.Contains(valid, g.action) {
		return spec{}, invalid("GRANT %q: %s has the actions %s, not %q", text, g.resource, strings.Join(valid, ", "), g.action)
	}
	if !validScope(g.scope) {
		return spec{}, invalid("GRANT %q: scope %q must be all, an ID, a name, or NAME.*", text, g.scope)
	}
	if g.action == actionCreate && slices.Contains(onlyAll, g.resource) && g.scope != ScopeAll {
		return spec{}, invalid("GRANT %q: %s:create has the scope all only", text, g.resource)
	}
	return g, nil
}

func namedApprover(g model.Grant) bool {
	return g.Source == model.GrantEvent && g.Resource == resourceWork && g.Action == actionApprove &&
		g.Scope != ScopeAll && !strings.HasSuffix(g.Scope, starSuffix)
}

func (s *Service) principal(ctx context.Context, caller, arg string, exists bool) (string, error) {
	if arg == me {
		return caller, nil
	}
	if strings.HasPrefix(arg, PersonPrefix) {
		return Person(arg)
	}
	ws, agent, ok := strings.Cut(arg, ".")
	if !ok || !api.CallerPattern().MatchString(ws) || !api.CallerPattern().MatchString(agent) {
		return "", invalid("PRINCIPAL %q must be person:NAME, WORKSPACE.AGENT or me", arg)
	}
	if !exists {
		return arg, nil
	}
	agents, err := s.roster.ListAgents(ctx, ws)
	if err != nil {
		return "", err
	}
	for _, a := range agents {
		if a.Name == agent {
			return arg, nil
		}
	}
	return "", apperror.New(apperror.NotFound, fmt.Sprintf("agent %s is not in workspace %s", agent, ws))
}

func (s *Service) Delegate(ctx context.Context, caller, principal, text string) (api.Grant, error) {
	g, err := parseSpec(text)
	if err != nil {
		return api.Grant{}, err
	}
	to, err := s.principal(ctx, caller, principal, true)
	if err != nil {
		return api.Grant{}, err
	}
	held, err := s.store.Covering(ctx, caller, g.resource, g.action, Wanted(g.scope))
	if err != nil {
		return api.Grant{}, err
	}
	if len(held) == 0 && g.resource == resourceWork && g.scope != ScopeAll && s.projects != nil {
		// A grant on a project covers the items in it, so the item's project is asked for.
		base := strings.TrimSuffix(g.scope, starSuffix)
		if projects, perr := s.projects(ctx, base); perr == nil && len(projects) > 0 {
			if held, err = s.store.Covering(ctx, caller, g.resource, g.action, Wanted(g.scope, projects...)); err != nil {
				return api.Grant{}, err
			}
		}
	}
	var usable []model.Grant
	for _, h := range held {
		if !namedApprover(h) {
			usable = append(usable, h)
		}
	}
	if len(usable) == 0 {
		msg := fmt.Sprintf("%s may not grant %s: needs %s", caller, g, g)
		if len(held) > 0 {
			msg += ", and the grant held is a named approver's own, which is not delegated"
		}
		return api.Grant{}, apperror.New(apperror.Forbidden, msg)
	}
	parent := usable[0]
	for _, h := range usable {
		if h.Scope == g.scope {
			parent = h
			break
		}
	}
	row, err := s.store.Delegate(ctx, parent, to, g.scope, caller, s.now())
	if err != nil {
		return api.Grant{}, err
	}
	return view(row), nil
}

func (s *Service) Remove(ctx context.Context, caller, id string) error {
	g, err := s.store.Find(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return apperror.New(apperror.NotFound, fmt.Sprintf("no grant %s", id))
	}
	if err != nil {
		return err
	}
	if g.Source != model.GrantDelegation || g.GrantedBy == nil || *g.GrantedBy != caller {
		return apperror.New(apperror.Forbidden, fmt.Sprintf("%s may not remove grant %s (%s): needs to be the one who made it, by grant new", caller, id, Format(g)))
	}
	err = s.store.Delete(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (s *Service) List(ctx context.Context, caller, to, by string) ([]api.Grant, error) {
	var err error
	if to != "" {
		if to, err = s.principal(ctx, caller, to, false); err != nil {
			return nil, err
		}
	}
	if by != "" {
		if by, err = s.principal(ctx, caller, by, false); err != nil {
			return nil, err
		}
	}
	rows, err := s.store.List(ctx, to, by)
	if err != nil {
		return nil, err
	}
	out := make([]api.Grant, len(rows))
	for i, r := range rows {
		out[i] = view(r)
	}
	return out, nil
}

func view(g model.Grant) api.Grant {
	out := api.Grant{ID: g.ID, Grant: Format(g), To: g.Principal, From: g.Source}
	if g.GrantedBy != nil {
		out.By = *g.GrantedBy
	}
	return out
}
