package assignment

import (
	"context"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/work"
)

// Enforcing says whether a missing grant refuses (true) or is only logged.
func (s *Service) Enforcing() bool { return s.checker.Mode() == grant.ModeEnforce }

// Checker is the one that decides a missing grant, for the services that check their own verbs.
func (s *Service) Checker() *grant.Checker { return s.checker }

// resolve reads item id and the projects its grants may be given on: its own project labels, or
// failing those the root goal's.
func (s *Service) resolve(ctx context.Context, id string) (work.Item, []string, error) {
	it, err := s.work.Show(ctx, Owner.Actor, id)
	if err != nil {
		return work.Item{}, nil, work.AppError(err)
	}
	projects := it.Projects()
	if root, _, ok := strings.Cut(id, "."); ok && len(projects) == 0 {
		r, err := s.work.Show(ctx, Owner.Actor, root)
		if err != nil {
			return work.Item{}, nil, work.AppError(err)
		}
		projects = r.Projects()
	}
	return it, projects, nil
}

// ProjectsOf is the projects of item id (its own label, else its root goal's), or none when it cannot be read.
func (s *Service) ProjectsOf(ctx context.Context, id string) ([]string, error) {
	if err := work.ValidateID(id); err != nil {
		return nil, nil
	}
	_, projects, err := s.resolve(ctx, id)
	return projects, err
}

// permit checks that c holds what verb needs on work item id, after the id is known to be valid
// and to exist (400, 404, then this). needs builds the list from the projects of the item. Grants
// that need no project are tried first, so the common case reads nothing from the work store.
// In log mode a failure of the lookup is logged and the request goes on.
func (s *Service) permit(ctx context.Context, c Caller, verb, id string, needs func(projects []string) []grant.Need) error {
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	missing, err := s.checker.Missing(ctx, c.Actor, needs(nil)...)
	if err == nil && missing == nil {
		return nil
	}
	if !s.Enforcing() && !s.projectMatters(ctx, c, needs(nil)) {
		return s.checker.Require(ctx, c.Actor, verb, "work", id, needs(nil)...)
	}
	_, projects, err := s.resolve(ctx, id)
	if err != nil {
		return s.lookupFailed(ctx, c, verb, id, err)
	}
	return s.checker.Require(ctx, c.Actor, verb, "work", id, needs(projects)...)
}

// projectMatters says whether the item's project could change a refusal; when it cannot, log mode
// need not read the item to log it. A failed lookup says it might.
func (s *Service) projectMatters(ctx context.Context, c Caller, needs []grant.Need) bool {
	ok, err := s.checker.NeedsProject(ctx, c.Actor, needs...)
	return err != nil || ok
}

func (s *Service) lookupFailed(ctx context.Context, c Caller, verb, id string, err error) error {
	if s.Enforcing() {
		return err
	}
	s.logger.WarnContext(ctx, "permission check failed", "who", c.Actor, "verb", verb, "item", id, "error", err)
	return nil
}

func workNeed(action, id string) func([]string) []grant.Need {
	return func(projects []string) []grant.Need { return []grant.Need{grant.WorkNeed(action, id, projects...)} }
}

func createUnder(parent string) func([]string) []grant.Need {
	return func(projects []string) []grant.Need {
		return []grant.Need{grant.WorkCreateUnderNeed(parent, projects...)}
	}
}

// PermitWork is the check of the verbs that need to have the item to work on it.
func (s *Service) PermitWork(ctx context.Context, c Caller, verb, id string) error {
	return s.permit(ctx, c, verb, id, workNeed("work", id))
}

// PermitContribute is the check of artifact new, of the comment commands and of work note (and its edits), named by verb in a refusal: the item's work, or its approve, so that an approver may
// add its review to the item it approves.
func (s *Service) PermitContribute(ctx context.Context, c Caller, verb, id string) error {
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	both := func(projects []string) []grant.Need {
		return []grant.Need{grant.WorkNeed("work", id, projects...), grant.WorkNeed("approve", id, projects...)}
	}
	held, err := s.holdsEither(ctx, c, both(nil))
	if err == nil && held {
		return nil
	}
	if s.Enforcing() || s.projectMatters(ctx, c, both(nil)) {
		_, projects, err := s.resolve(ctx, id)
		if err != nil {
			return s.lookupFailed(ctx, c, verb, id, err)
		}
		if held, err = s.holdsEither(ctx, c, both(projects)); err == nil && held {
			return nil
		}
	}
	if err != nil {
		if s.Enforcing() {
			return err
		}
		s.logger.WarnContext(ctx, "permission check failed", "who", c.Actor, "verb", verb, "item", id, "error", err)
		return nil
	}
	n := both(nil)
	return s.checker.Refuse(ctx, c.Actor, verb, "work", id, "needs "+n[0].String()+" or "+n[1].String())
}

// holdsEither says whether c holds any one of needs.
func (s *Service) holdsEither(ctx context.Context, c Caller, needs []grant.Need) (bool, error) {
	for _, n := range needs {
		ok, err := s.checker.Holds(ctx, c.Actor, n)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func (s *Service) permitClose(ctx context.Context, c Caller, id string, force bool) error {
	if force {
		return s.permit(ctx, c, "close --force", id, workNeed("manage", id))
	}
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	both := []grant.Need{grant.WorkNeed("work", id), grant.WorkNeed("approve", id)}
	if !s.Enforcing() && !s.projectMatters(ctx, c, both) {
		missing, err := s.checker.Missing(ctx, c.Actor, both[0])
		if err == nil && missing != nil {
			if other, err := s.checker.Missing(ctx, c.Actor, both[1]); err == nil && other != nil {
				// Neither: whichever the item asks for is missing, and the item need not be read to say so.
				return s.checker.Refuse(ctx, c.Actor, "close", "work", id, both[0].String()+" or "+both[1].String())
			}
		}
	}
	it, projects, err := s.resolve(ctx, id)
	if err != nil {
		return s.lookupFailed(ctx, c, "close", id, err)
	}
	return s.checker.Require(ctx, c.Actor, "close", "work", id, grant.WorkNeed(closeAction(it), id, projects...))
}

// closeAction is what closing item it asks for: approve when it awaits approval or has an approver,
// else work.
func closeAction(it work.Item) string {
	approver, _ := it.Approver()
	if it.Marked() || (approver != "" && approver != api.ApproverNone) {
		return "approve"
	}
	return "work"
}
