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
	tagged, err := s.takeByTag(ctx, items)
	if err != nil {
		return api.GrantCheckResponse{}, err
	}
	out.Lines = append(out.Lines, tagged...)
	out.Refuse += len(tagged)
	return out, nil
}

// takeByTag is a line for each ready task with a tag and no assignee in a goal given to a workspace: an
// agent tagged for it would try to take it, which take refuses whatever it holds. items are in ID order.
func (s *Service) takeByTag(ctx context.Context, items []work.Item) ([]api.GrantCheckLine, error) {
	var tasks []work.Item
	for _, it := range items {
		// bd list gives no dependency's status, so what it waits for is read from bd ready below.
		bare := it
		bare.Dependencies = nil
		if it.Type == "task" && it.Assignee == "" && bare.NotReady() == "" && len(it.Tags()) > 0 {
			tasks = append(tasks, it)
		}
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	ready, err := s.work.ReadyTasks(ctx)
	if err != nil {
		return nil, work.AppError(err)
	}
	isReady := map[string]bool{}
	for _, it := range ready {
		isReady[it.ID] = true
	}
	tasks = slices.DeleteFunc(tasks, func(it work.Item) bool { return !isReady[it.ID] })
	if len(tasks) == 0 {
		return nil, nil
	}
	type agent struct {
		principal string
		goals     []api.Goal
		tags      []string
	}
	workspaces, err := s.roster.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	var given []api.Goal
	var agents []agent
	for _, w := range workspaces {
		goals, err := s.List(ctx, w.Name)
		if err != nil {
			return nil, err
		}
		if len(goals) == 0 {
			continue
		}
		given = append(given, goals...)
		list, err := s.roster.ListAgents(ctx, w.Name)
		if err != nil {
			return nil, err
		}
		for _, a := range list {
			agents = append(agents, agent{principal: w.Name + "." + a.Name, goals: goals, tags: a.Tags})
		}
	}
	var out []api.GrantCheckLine
	for _, it := range tasks {
		if !work.InScope(it.ID, given) {
			continue
		}
		tags := it.Tags()
		var matched []string
		for _, a := range agents {
			if work.InScope(it.ID, a.goals) && slices.ContainsFunc(tags, func(t string) bool { return slices.Contains(a.tags, t) }) {
				matched = append(matched, a.principal)
			}
		}
		principal, target := "tag:"+tags[0], "WS.NAME"
		if len(matched) == 1 {
			principal, target = matched[0], matched[0]
		}
		out = append(out, api.GrantCheckLine{
			Principal: principal,
			Grant:     "take by tag",
			Why:       fmt.Sprintf("%s has tag %s and no assignee", it.ID, strings.Join(tags, ",")),
			Status:    api.GrantCheckRefuse,
			Fix:       fmt.Sprintf("utena work assign %s %s", it.ID, target),
		})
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
