package assignment

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/work"
)

// GrantCheck lists the needs that today's items and people imply, from the same Need constructors
// the checks use, each marked ok or WOULD REFUSE with the command that would fix it.
func (s *Service) GrantCheck(ctx context.Context) (api.GrantCheckResponse, error) {
	items, err := s.work.OpenFull(ctx)
	if err != nil {
		return api.GrantCheckResponse{}, work.AppError(err)
	}
	slices.SortFunc(items, func(a, b work.Item) int { return cmp.Compare(a.ID, b.ID) })
	projectOf := map[string][]string{}
	for _, it := range items {
		if ps := it.Projects(); len(ps) > 0 {
			projectOf[it.ID] = ps
		}
	}
	type want struct {
		principal string
		need      grant.Need
		why       []string
	}
	var wants []*want
	index := map[string]*want{}
	add := func(principal string, n grant.Need, why string) {
		if principal == "" || principal == api.ApproverNone || principal == grant.StoredOwner {
			return
		}
		key := principal + " " + n.String()
		if w, ok := index[key]; ok {
			w.why = append(w.why, why)
			return
		}
		w := &want{principal: principal, need: n, why: []string{why}}
		index[key] = w
		wants = append(wants, w)
	}
	for _, it := range items {
		if it.Type != "task" && it.Type != "epic" {
			continue
		}
		projects := projectOf[it.ID]
		if root, _, ok := strings.Cut(it.ID, "."); ok && len(projects) == 0 {
			projects = projectOf[root]
		}
		need := func(action string) grant.Need { return grant.WorkNeed(action, it.ID, projects...) }
		add(it.Assignee, need("work"), "assignee of "+it.ID)
		if approver, _ := it.Approver(); approver != "" {
			add(approver, need("approve"), "approver of "+it.ID)
		}
		add(it.Creator, need("manage"), "creator of "+it.ID)
		if it.Type == "epic" && it.Assignee != "" {
			add(it.Assignee, grant.WorkUnderNeed("create", it.ID, projects...), "lead of "+it.ID+": creates its tasks")
			add(it.Assignee, grant.WorkUnderNeed("work", it.ID, projects...), "lead of "+it.ID+": writes its tasks' notes")
		}
		if it.Parent != "" {
			add(it.Creator, grant.WorkCreateUnderNeed(it.Parent, projects...), "created "+it.ID+" under "+it.Parent)
		}
	}
	handedOver, err := s.grants.HandedOver(ctx)
	if err != nil {
		return api.GrantCheckResponse{}, err
	}
	if handedOver != "" {
		names, err := s.grants.Projects(ctx)
		if err != nil {
			return api.GrantCheckResponse{}, err
		}
		for _, p := range names {
			add(handedOver, grant.WorkCreateNeed(p), "hand-over person creating in "+p)
		}
	}
	out := api.GrantCheckResponse{Lines: []api.GrantCheckLine{}}
	for _, w := range wants {
		ok, err := s.checker.Holds(ctx, w.principal, w.need)
		if err != nil {
			return api.GrantCheckResponse{}, err
		}
		line := api.GrantCheckLine{Principal: w.principal, Grant: w.need.String(), Why: strings.Join(w.why, ", "), Status: api.GrantCheckOK}
		if ok {
			out.OK++
		} else {
			line.Status = api.GrantCheckRefuse
			line.Fix = fmt.Sprintf("utena grant new %s '%s'", w.principal, grantFor(w.need))
			out.Refuse++
		}
		out.Lines = append(out.Lines, line)
	}
	return out, nil
}

// grantFor is the grant to give for n: a create need is given as P.*, the form the hand-over writes;
// a scope that is already X.* is kept.
func grantFor(n grant.Need) string {
	if n.Action == "create" && !strings.HasSuffix(n.Scope, ".*") {
		return n.Resource + ":" + n.Scope + ".*:" + n.Action
	}
	return n.String()
}
