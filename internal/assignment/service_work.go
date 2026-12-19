package assignment

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/work"
)

type Caller struct {
	Actor     string
	Workspace string
	Agent     string
	Tags      []string
}

func (c Caller) IsAgent() bool { return c.Workspace != "" }

var Owner = Caller{Actor: "owner"}

func rule(format string, args ...any) error {
	return apperror.New(apperror.Conflict, fmt.Sprintf(format, args...))
}

func invalid(format string, args ...any) error {
	return apperror.New(apperror.Invalid, fmt.Sprintf(format, args...))
}

func checkName(what, name string) error {
	if !api.CallerPattern().MatchString(name) {
		return invalid("%s %q must match %s", what, name, api.CallerPattern())
	}
	return nil
}

func notInWorkspace(agent, ws string) error {
	return apperror.New(apperror.NotFound, fmt.Sprintf("agent %s is not in workspace %s on the utena server", agent, ws))
}

func (s *Service) agentIn(ctx context.Context, ws, agent string) (api.Agent, error) {
	agents, err := s.roster.ListAgents(ctx, ws)
	var app *apperror.Error
	if errors.As(err, &app) && app.Category == apperror.NotFound {
		return api.Agent{}, notInWorkspace(agent, ws)
	}
	if err != nil {
		return api.Agent{}, err
	}
	for _, a := range agents {
		if a.Name == agent {
			return a, nil
		}
	}
	return api.Agent{}, notInWorkspace(agent, ws)
}

const personPrefix = "person:"

var uuidPattern = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func personName(ctx context.Context) (string, error) {
	if name := api.Username(ctx); api.PersonPattern().MatchString(name) {
		return name, nil
	}
	if name := api.Subject(ctx); api.PersonPattern().MatchString(name) {
		return name, nil
	}
	return "", apperror.New(apperror.Unauthorized, "the login has no usable name: give the account a username at the provider")
}

// DisplayName is the name that a stored actor (an artifact's author, say) reads as.
func (s *Service) DisplayName(stored string) string { return s.work.Name(stored) }

// seen records that a person signed in, so that they can be given work by name.
func (s *Service) seen(ctx context.Context, name string) error {
	if s.people == nil {
		return nil
	}
	if uuidPattern.MatchString(name) {
		return nil // a login named by its uuid has no name to be known by
	}
	return s.people.Seen(ctx, name, api.Subject(ctx))
}

func (s *Service) Caller(ctx context.Context, header string) (Caller, error) {
	if header == "" {
		if api.Subject(ctx) == "" {
			if name := api.Username(ctx); api.PersonPattern().MatchString(name) {
				if err := s.seen(ctx, name); err != nil {
					return Caller{}, err
				}
				return Caller{Actor: personPrefix + name}, nil
			}
			return Owner, nil
		}
		name, err := personName(ctx)
		if err != nil {
			return Caller{}, err
		}
		if err := s.seen(ctx, name); err != nil {
			return Caller{}, err
		}
		return Caller{Actor: personPrefix + name}, nil
	}
	ws, agent, ok := strings.Cut(header, ".")
	if !ok || !api.CallerPattern().MatchString(ws) || !api.CallerPattern().MatchString(agent) {
		return Caller{}, invalid("the %s header %q must be WORKSPACE.AGENT, each matching %s", api.CallerHeader, header, api.CallerPattern())
	}
	a, err := s.agentIn(ctx, ws, agent)
	if err != nil {
		return Caller{}, err
	}
	if err := s.checkToken(ctx, ws, agent); err != nil {
		return Caller{}, err
	}
	return Caller{Actor: ws + "." + agent, Workspace: ws, Agent: agent, Tags: a.Tags}, nil
}

// checkToken judges the Utena-Agent-Token of a call that names an agent. In log mode anything but ok is
// a warning and the call goes on; in enforce mode it is refused.
func (s *Service) checkToken(ctx context.Context, ws, agent string) error {
	outcome, err := s.roster.CheckToken(ctx, ws, agent, api.AgentToken(ctx))
	if err != nil {
		return err
	}
	if outcome == identity.OK {
		return nil
	}
	name := ws + "." + agent
	if s.tokens == identity.Enforce {
		return apperror.New(apperror.Unauthorized, fmt.Sprintf("agent %s: token missing or wrong", name))
	}
	s.logger.WarnContext(ctx, "agent token", "agent", name, "outcome", string(outcome), "path", api.RequestPath(ctx))
	return nil
}

func (s *Service) Actor(ctx context.Context, header string) (string, error) {
	c, err := s.Caller(ctx, header)
	return c.Actor, err
}

func items(list []work.Item) []api.WorkItem {
	out := make([]api.WorkItem, len(list))
	for i, it := range list {
		out[i] = it.API()
	}
	return out
}

func (s *Service) New(ctx context.Context, c Caller, req api.NewWorkRequest) (string, error) {
	if err := work.ValidateText("TITLE", req.Title); err != nil {
		return "", work.AppError(err)
	}
	if req.Parent == "" {
		if len(req.Tags) > 0 {
			return "", invalid("tags go with a parent")
		}
		if req.Project == "" {
			return "", invalid("a goal needs a project")
		}
		if _, err := s.projects.Named(ctx, req.Project); err != nil {
			return "", err
		}
		approver, err := s.approverFor(ctx, c, req.Approver)
		if err != nil {
			return "", err
		}
		if err := s.checker.Require(ctx, c.Actor, "create", "goal in project", req.Project, grant.WorkCreateNeed(req.Project)); err != nil {
			return "", err
		}
		id, err := s.work.NewGoal(ctx, c.Actor, req.Title, req.Project, approver, req.After, req.Links, work.Text{Description: req.Description, Acceptance: req.Acceptance})
		if err != nil {
			return "", work.AppError(err)
		}
		return id, s.created(ctx, c, id, approver)
	}
	approver, err := s.approverFor(ctx, c, req.Approver)
	if err != nil {
		return "", err
	}
	if err := s.permit(ctx, c, "create", req.Parent, createUnder(req.Parent)); err != nil {
		return "", err
	}
	id, err := s.work.NewTask(ctx, c.Actor, req.Title, req.Parent, req.Project, approver, req.After, req.Tags, req.Links, work.Text{Description: req.Description, Acceptance: req.Acceptance})
	if err != nil {
		return "", work.AppError(err)
	}
	return id, s.created(ctx, c, id, approver)
}

// principal checks a person:NAME or WS.NAME; an agent must exist in the roster.
func (s *Service) principal(ctx context.Context, p string) error {
	if name, ok := strings.CutPrefix(p, personPrefix); ok {
		if !api.PersonPattern().MatchString(name) {
			return invalid("person %q must match %s", name, api.PersonPattern())
		}
		return nil
	}
	ws, agent, ok := strings.Cut(p, ".")
	if !ok || !api.CallerPattern().MatchString(ws) || !api.CallerPattern().MatchString(agent) {
		return invalid("%q must be me, person:NAME or WORKSPACE.AGENT", p)
	}
	_, err := s.agentIn(ctx, ws, agent)
	return err
}

func (s *Service) approverFor(ctx context.Context, c Caller, approver string) (string, error) {
	switch approver {
	case "", "me":
		return c.Actor, nil
	case api.ApproverNone:
		return approver, nil
	}
	return approver, s.principal(ctx, approver)
}

// filterActor resolves me and checks the shape of a list filter; it does not look anyone up.
func filterActor(c Caller, what, p string) (string, error) {
	switch p {
	case "":
		return "", nil
	case "me":
		return c.Actor, nil
	}
	if name, ok := strings.CutPrefix(p, personPrefix); ok && api.PersonPattern().MatchString(name) {
		return p, nil
	}
	if ws, agent, ok := strings.Cut(p, "."); ok && api.CallerPattern().MatchString(ws) && api.CallerPattern().MatchString(agent) {
		return p, nil
	}
	return "", invalid("%s %q must be me, person:NAME or WORKSPACE.AGENT", what, p)
}

// Done marks an item done. Its assignee needs work on it; a goal can also be closed by anyone with manage on it,
// since a goal is never approved (under enforce only: log mode keeps the assignee rule).
func (s *Service) Done(ctx context.Context, c Caller, id, reason string) error {
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	it, err := s.work.Show(ctx, c.Actor, id)
	if err != nil {
		return work.AppError(err)
	}
	action := "work"
	if it.Type == "epic" && it.Assignee != c.Actor {
		action = "manage"
		if s.Enforcing() {
			ctx = work.ByManage(ctx)
		}
	}
	if err := s.permit(ctx, c, "done", id, workNeed(action, id)); err != nil {
		return err
	}
	return work.AppError(s.work.Done(ctx, c.Actor, id, reason))
}

// permitApprove checks the grant to approve id. Under enforce the grant, not the approver label, says who may.
func (s *Service) permitApprove(ctx context.Context, c Caller, verb, id string) (context.Context, error) {
	if err := s.permit(ctx, c, verb, id, workNeed("approve", id)); err != nil {
		return ctx, err
	}
	if s.Enforcing() {
		ctx = work.ByGrant(ctx)
	}
	return ctx, nil
}

func (s *Service) Approve(ctx context.Context, c Caller, id, reason string) error {
	ctx, err := s.permitApprove(ctx, c, "approve", id)
	if err != nil {
		return err
	}
	return work.AppError(s.work.Approve(ctx, c.Actor, id, reason))
}

func (s *Service) SendBack(ctx context.Context, c Caller, id, reason string) error {
	ctx, err := s.permitApprove(ctx, c, "send-back", id)
	if err != nil {
		return err
	}
	return work.AppError(s.work.SendBack(ctx, c.Actor, id, reason))
}

func (s *Service) Wait(ctx context.Context, c Caller, id string, req api.WorkWaitRequest) (string, error) {
	if err := s.PermitWork(ctx, c, "wait", id); err != nil {
		return "", err
	}
	gate, err := s.work.NewWait(ctx, c.Actor, id, req.Text, req.Link)
	return gate, work.AppError(err)
}

func (s *Service) ListWork(ctx context.Context, c Caller, q api.WorkQuery) (api.WorkListResponse, error) {
	creator, err := filterActor(c, "creator", q.Creator)
	if err != nil {
		return api.WorkListResponse{}, err
	}
	out, err := s.listWork(ctx, c, q)
	if err != nil {
		return out, err
	}
	if plainOpenList(q) {
		if err := s.markClosedGoals(ctx, c, out.Items); err != nil {
			return api.WorkListResponse{}, err
		}
	}
	if creator == "" {
		return out, nil
	}
	out.Items = slices.DeleteFunc(out.Items, func(it api.WorkItem) bool { return it.Creator != creator })
	return out, nil
}

func (s *Service) listWork(ctx context.Context, c Caller, q api.WorkQuery) (api.WorkListResponse, error) {
	assignee, err := filterActor(c, "assignee", q.Assignee)
	if err != nil {
		return api.WorkListResponse{}, err
	}
	approver, err := filterActor(c, "approver", q.Approver)
	if err != nil {
		return api.WorkListResponse{}, err
	}
	filtered := assignee != "" || approver != "" || q.Done
	if filtered && (q.Ready || q.Blocked || q.Mine) {
		return api.WorkListResponse{}, invalid("assignee, approver and done do not go with ready, blocked or mine")
	}
	kind := work.ListOpen
	switch {
	case q.Ready && q.Mine:
		if err := requireTaker(c); err != nil {
			return api.WorkListResponse{}, err
		}
		kind = work.ListReady
		q.Tags = slices.Concat(q.Tags, c.Tags)
	case q.Ready:
		kind = work.ListReady
	case q.Blocked:
		kind = work.ListBlocked
	case q.Mine:
		kind = work.ListMine
	}
	oneProcess := kind == work.ListOpen && !q.All && !filtered
	if c.IsAgent() && kind != work.ListMine && assignee == "" {
		goals, err := s.List(ctx, c.Workspace)
		if err != nil {
			return api.WorkListResponse{}, err
		}
		scoped := work.ScopedOptions{Goals: goals, Project: q.Project, Tags: q.Tags, Kind: kind, All: q.All, Approver: approver, Done: q.Done, Actor: c.Actor}
		var out api.WorkListResponse
		if oneProcess {
			out, err = listedOpen(s.work.ListOpenScoped(ctx, c.Actor, scoped))
		} else {
			list, listErr := s.work.ListScoped(ctx, c.Actor, scoped)
			out, err = s.listed(ctx, c, kind, list, listErr)
		}
		out.NoGoals = err == nil && len(goals) == 0 && len(out.Items) == 0
		return out, err
	}
	if oneProcess {
		return listedOpen(s.work.ListOpen(ctx, c.Actor, work.ListOptions{Project: q.Project, Tags: q.Tags}))
	}
	list, err := s.work.List(ctx, c.Actor, work.ListOptions{Project: q.Project, Tags: q.Tags, Kind: kind, All: q.All, Assignee: assignee, Approver: approver, Done: q.Done})
	return s.listed(ctx, c, kind, list, err)
}

func listedOpen(list work.OpenList, err error) (api.WorkListResponse, error) {
	if err != nil {
		return api.WorkListResponse{}, work.AppError(err)
	}
	return api.WorkListResponse{Items: items(list.Items), WaitingOn: items(list.WaitingOn)}, nil
}

func (s *Service) listed(ctx context.Context, c Caller, kind work.ListKind, list []work.Item, err error) (api.WorkListResponse, error) {
	if err != nil {
		return api.WorkListResponse{}, work.AppError(err)
	}
	if kind == work.ListReady {
		return api.WorkListResponse{Items: items(list), WaitingOn: []api.WorkItem{}}, nil
	}
	waiting, err := s.openItems(ctx, c, work.WaitingIDs(list))
	if err != nil {
		return api.WorkListResponse{}, err
	}
	return api.WorkListResponse{Items: items(list), WaitingOn: waiting}, nil
}

func (s *Service) openItems(ctx context.Context, c Caller, ids []string) ([]api.WorkItem, error) {
	slices.Sort(ids)
	open, err := s.work.OpenItems(ctx, c.Actor, ids)
	if err != nil {
		return nil, work.AppError(err)
	}
	return items(open), nil
}

func (s *Service) Show(ctx context.Context, c Caller, id string) (api.WorkShowResponse, error) {
	kidsCtx, cancelKids := context.WithCancel(ctx)
	defer cancelKids()
	type children struct {
		items []work.Item
		err   error
	}
	type waits struct {
		items []api.WorkItem
		err   error
	}
	kidsDone := make(chan children, 1)
	go func() {
		var r children
		r.err = work.Guard(func() (err error) {
			r.items, err = s.work.Children(kidsCtx, c.Actor, id)
			return err
		})
		kidsDone <- r
	}()
	it, err := s.work.Show(ctx, c.Actor, id)
	if err != nil {
		cancelKids()
		<-kidsDone
		return api.WorkShowResponse{}, work.AppError(err)
	}
	waitsDone := make(chan waits, 1)
	go func() {
		var r waits
		r.err = work.Guard(func() (err error) {
			r.items, err = s.openItems(kidsCtx, c, it.After())
			return err
		})
		waitsDone <- r
	}()
	kidsResult := <-kidsDone
	if kidsResult.err != nil {
		cancelKids()
		<-waitsDone
		return api.WorkShowResponse{}, work.AppError(kidsResult.err)
	}
	waiting := <-waitsDone
	if waiting.err != nil {
		return api.WorkShowResponse{}, waiting.err
	}
	shown := it.API()
	shown.TasksClosed = allTasksClosed(it, kidsResult.items)
	return api.WorkShowResponse{Item: shown, Tasks: items(kidsResult.items), WaitingOn: waiting.items}, nil
}

// plainOpenList is the open work list with no state or person filter: the one that shows goals as a tree.
func plainOpenList(q api.WorkQuery) bool {
	return !q.All && !q.Ready && !q.Blocked && !q.Mine && !q.Done && q.Assignee == "" && q.Approver == ""
}

// allTasksClosed reports an open goal that has tasks, all closed.
func allTasksClosed(goal work.Item, kids []work.Item) bool {
	if goal.Type != "epic" || goal.Status == "closed" || len(kids) == 0 {
		return false
	}
	return !slices.ContainsFunc(kids, func(k work.Item) bool { return k.Status != "closed" })
}

// markClosedGoals sets TasksClosed on the open goals of list whose tasks are all closed.
func (s *Service) markClosedGoals(ctx context.Context, c Caller, list []api.WorkItem) error {
	hasOpen := map[string]bool{}
	for _, it := range list {
		if it.Type == "task" && it.Status != "closed" {
			hasOpen[it.Parent] = true
		}
	}
	var at []int
	for i, it := range list {
		// A goal with an open task in the list cannot have all its tasks closed: that read is saved.
		if it.Type == "goal" && it.Status != "closed" && !hasOpen[it.ID] {
			at = append(at, i)
		}
	}
	if len(at) == 0 {
		return nil
	}
	err := work.Each(ctx, len(at), func(ctx context.Context, n int) error {
		kids, err := s.work.Children(ctx, c.Actor, list[at[n]].ID)
		if err != nil {
			return err
		}
		list[at[n]].TasksClosed = len(kids) > 0 && !slices.ContainsFunc(kids, func(k work.Item) bool { return k.Status != "closed" })
		return nil
	})
	return work.AppError(err)
}

func (s *Service) Item(ctx context.Context, c Caller, id string) (api.WorkItem, error) {
	it, err := s.work.Show(ctx, c.Actor, id)
	if err != nil {
		return api.WorkItem{}, work.AppError(err)
	}
	return it.API(), nil
}

// EditNote replaces note n of an item with text, or removes it when text is nil.
func (s *Service) EditNote(ctx context.Context, c Caller, id string, n int, text *string) error {
	if err := s.PermitContribute(ctx, c, "note", id); err != nil {
		return err
	}
	return work.AppError(s.work.EditNote(ctx, c.Actor, id, n, text))
}

func (s *Service) Note(ctx context.Context, c Caller, id, text string) error {
	if err := s.PermitContribute(ctx, c, "note", id); err != nil {
		return err
	}
	return work.AppError(s.work.Note(ctx, c.Actor, id, text))
}

func (s *Service) Tag(ctx context.Context, c Caller, id string, tags []string, remove bool) error {
	if err := s.PermitWork(ctx, c, "tag", id); err != nil {
		return err
	}
	return work.AppError(s.work.Tag(ctx, c.Actor, id, tags, remove))
}

func (s *Service) Retitle(ctx context.Context, c Caller, id, title string) error {
	if err := s.permit(ctx, c, "edit", id, workNeed("manage", id)); err != nil {
		return err
	}
	return work.AppError(s.work.Retitle(ctx, c.Actor, id, title))
}

func (s *Service) SetText(ctx context.Context, c Caller, id string, req api.WorkTextRequest) error {
	if err := s.permit(ctx, c, "edit", id, workNeed("manage", id)); err != nil {
		return err
	}
	return work.AppError(s.work.SetText(ctx, c.Actor, id, req.Description, req.Acceptance))
}

func (s *Service) AddAfter(ctx context.Context, c Caller, id string, deps []string) error {
	if err := s.permit(ctx, c, "edit", id, workNeed("manage", id)); err != nil {
		return err
	}
	return work.AppError(s.work.AddAfter(ctx, c.Actor, id, deps))
}

func (s *Service) RemoveAfter(ctx context.Context, c Caller, id, dep string) error {
	if err := s.permit(ctx, c, "edit", id, workNeed("manage", id)); err != nil {
		return err
	}
	return work.AppError(s.work.RemoveAfter(ctx, c.Actor, id, dep))
}

func (s *Service) Close(ctx context.Context, c Caller, id, reason string, force bool) error {
	if force && c.IsAgent() {
		return invalid("--force is for a person, not for an agent")
	}
	if err := s.permitClose(ctx, c, id, force); err != nil {
		return err
	}
	return work.AppError(s.work.Close(ctx, c.Actor, id, reason, force))
}

// Cancel closes a task that is held or blocked, as close --force does, for whoever manages it.
func (s *Service) Cancel(ctx context.Context, c Caller, id, reason string) error {
	if err := s.permit(ctx, c, "cancel", id, workNeed("manage", id)); err != nil {
		return err
	}
	return work.AppError(s.work.Close(ctx, c.Actor, id, reason, true))
}

func (s *Service) Move(ctx context.Context, c Caller, id, projectName string) error {
	ctx = context.WithoutCancel(ctx)
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	p, err := s.projects.Named(ctx, projectName)
	if err != nil {
		return err
	}
	if err := s.permit(ctx, c, "move", id, func(projects []string) []grant.Need {
		return []grant.Need{grant.WorkNeed("manage", id, projects...), grant.WorkCreateNeed(projectName)}
	}); err != nil {
		return err
	}
	var recordErr error
	err = s.work.Move(ctx, c.Actor, id, projectName, func(ctx context.Context) error {
		recordErr = s.store.SetProjectOfGoal(ctx, id, p.ID)
		return recordErr
	})
	if recordErr != nil {
		return recordErr
	}
	return work.AppError(err)
}

func (s *Service) AssignWork(ctx context.Context, c Caller, id, ws, agent string) error {
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	if err := checkName("workspace", ws); err != nil {
		return err
	}
	if agent != "" {
		if err := checkName("agent", agent); err != nil {
			return err
		}
		if _, err := s.agentIn(ctx, ws, agent); err != nil {
			return err
		}
		if err := s.permit(ctx, c, "assign", id, workNeed("manage", id)); err != nil {
			return err
		}
		it, err := s.work.Show(ctx, Owner.Actor, id)
		if err != nil {
			return work.AppError(err)
		}
		if it.Type != "epic" {
			return s.claimItem(ctx, ws+"."+agent, id, it)
		}
		if err := s.assignGoal(ctx, ws, id, it); err != nil {
			return err
		}
		if err := s.work.SetAssignee(ctx, id, ws+"."+agent); err != nil {
			return work.AppError(err)
		}
		return s.setWorker(ctx, it, ws+"."+agent)
	}
	if _, err := s.roster.Find(ctx, ws); err != nil {
		return err
	}
	if err := s.permit(ctx, c, "assign", id, workNeed("manage", id)); err != nil {
		return err
	}
	it, err := s.work.Show(ctx, Owner.Actor, id)
	if err != nil {
		return work.AppError(err)
	}
	return s.assignGoal(ctx, ws, id, it)
}

func (s *Service) assignGoal(ctx context.Context, ws, id string, it work.Item) error {
	projects := it.Projects()
	switch {
	case it.Type != "epic":
		return rule("%s is a %s, not a goal; give NAME to give a task to an agent", id, it.Type)
	case it.Parent != "":
		return rule("%s is inside %s; give the goal", id, it.Parent)
	case it.Status == "closed":
		return rule("%s is closed", id)
	case len(projects) == 0:
		return rule("%s has no project label", id)
	case len(projects) > 1:
		return rule("%s has more than one project label", id)
	}
	return s.Assign(ctx, ws, id, projects[0])
}

func (s *Service) AssignPerson(ctx context.Context, who Caller, id, person string) error {
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	if person != "me" && person != "owner" && !api.PersonPattern().MatchString(person) {
		return invalid("person %q must be me, owner or match %s", person, api.PersonPattern())
	}
	if err := s.permit(ctx, who, "assign", id, workNeed("manage", id)); err != nil {
		return err
	}
	var actor string
	switch person {
	case "me":
		actor = who.Actor
	case "owner":
		actor = cmp.Or(s.work.OwnerAlias(), Owner.Actor)
	default:
		if err := s.requirePerson(ctx, person); err != nil {
			return err
		}
		actor = personPrefix + person
	}
	return s.claimReady(ctx, actor, id)
}

// requirePerson refuses a name that is an agent (exit 2) or that no one has signed in as (exit 1).
func (s *Service) requirePerson(ctx context.Context, name string) error {
	if ws, agent, ok := strings.Cut(name, "."); ok && api.CallerPattern().MatchString(ws) && api.CallerPattern().MatchString(agent) {
		_, err := s.agentIn(ctx, ws, agent)
		var app *apperror.Error
		switch {
		case err == nil:
			return invalid("that is an agent: use work assign ID %s", name)
		case !errors.As(err, &app) || app.Category != apperror.NotFound:
			return err
		}
	}
	if s.people == nil {
		return nil
	}
	known, err := s.people.Known(ctx, name)
	if err != nil {
		return err
	}
	if !known {
		return rule("%s is not a person this server knows: they sign in once first", name)
	}
	return nil
}

func (s *Service) claimReady(ctx context.Context, actor, id string) error {
	it, err := s.work.Show(ctx, Owner.Actor, id)
	if err != nil {
		return work.AppError(err)
	}
	return s.claimItem(ctx, actor, id, it)
}

func (s *Service) claimItem(ctx context.Context, actor, id string, it work.Item) error {
	reason := it.NotReady()
	if reason == "" {
		var err error
		if reason, err = s.work.GoalWait(ctx, Owner.Actor, it); err != nil {
			return work.AppError(err)
		}
	}
	if reason != "" {
		return rule("%s is not ready: %s", id, reason)
	}
	if err := s.work.Claim(ctx, actor, id); err != nil {
		return work.AppError(err)
	}
	return s.setWorker(ctx, it, actor)
}

func (s *Service) Take(ctx context.Context, c Caller, id string) (api.WorkItem, error) {
	if err := work.ValidateID(id); err != nil {
		return api.WorkItem{}, work.AppError(err)
	}
	it, err := s.work.Show(ctx, c.Actor, id)
	if err != nil {
		return api.WorkItem{}, work.AppError(err)
	}
	if it.Assignee != c.Actor {
		if err := s.checker.Refuse(ctx, c.Actor, "take", "work", id, "use work assign"); err != nil {
			return api.WorkItem{}, err
		}
	}
	heldByCaller := it.Type == "task" && it.Assignee == c.Actor && !it.Marked()
	if c.IsAgent() && !heldByCaller {
		goals, err := s.List(ctx, c.Workspace)
		if err != nil {
			return api.WorkItem{}, err
		}
		if !work.InScope(id, goals) {
			return api.WorkItem{}, rule("%s is not in a goal given to workspace %s", id, c.Workspace)
		}
	}
	if !heldByCaller {
		reason := it.NotReady()
		if reason == "" {
			if reason, err = s.work.GoalWait(ctx, c.Actor, it); err != nil {
				return api.WorkItem{}, work.AppError(err)
			}
		}
		if reason != "" {
			return api.WorkItem{}, rule("%s is not ready: %s", id, reason)
		}
	}
	if err := s.work.Claim(ctx, c.Actor, id); err != nil {
		return api.WorkItem{}, work.AppError(err)
	}
	if err := s.setWorker(ctx, it, c.Actor); err != nil {
		return api.WorkItem{}, err
	}
	return it.API(), nil
}

func requireTaker(c Caller) error {
	if !c.IsAgent() {
		return invalid("without an ID the caller must be an agent: set UTENA_WORKSPACE and UTENA_AGENT")
	}
	if len(c.Tags) == 0 {
		return invalid("this agent has no tags; give it --tag at agent new, or pass an ID")
	}
	return nil
}

func (s *Service) TakeNext(ctx context.Context, c Caller) ([]api.WorkItem, error) {
	if err := requireTaker(c); err != nil {
		return nil, err
	}
	if err := s.checker.Refuse(ctx, c.Actor, "take", "work", "", "use work assign"); err != nil {
		return nil, err
	}
	goals, err := s.List(ctx, c.Workspace)
	if err != nil {
		return nil, err
	}
	for _, p := range goals {
		claimed, err := s.work.ClaimReady(ctx, c.Actor, p.ID, c.Tags)
		if err != nil {
			return nil, work.AppError(err)
		}
		if len(claimed) > 0 {
			for _, it := range claimed {
				if err := s.setWorker(ctx, it, c.Actor); err != nil {
					return nil, err
				}
			}
			return items(claimed), nil
		}
	}
	return []api.WorkItem{}, nil
}

// ReleaseWork gives an item back. Its assignee gives back its own with work:ID:work, the inverse of
// being assigned; anyone else needs work:ID:manage.
func (s *Service) ReleaseWork(ctx context.Context, c Caller, id string) error {
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	it, err := s.work.Show(ctx, c.Actor, id)
	if err != nil {
		return work.AppError(err)
	}
	action := "manage"
	if it.Assignee != "" && it.Assignee == c.Actor {
		action = "work"
	}
	if err := s.permit(ctx, c, "release", id, workNeed(action, id)); err != nil {
		return err
	}
	switch it.Type {
	case "task":
		if it.Marked() {
			return work.AppError(work.MarkedRelease(id))
		}
		if it.Assignee != "" && it.Assignee != c.Actor {
			return rule("%s is held by %s, not %s: ask whoever manages it to run work unassign %s", id, it.Assignee, c.Actor, id)
		}
		if err := s.work.Unclaim(ctx, cmp.Or(it.Holder(), c.Actor), id); err != nil {
			return work.AppError(err)
		}
		return s.setWorker(ctx, it, "")
	case "epic":
		return s.releaseGoal(ctx, c.Actor, it, it.Assignee != "")
	}
	return rule("%s is a %s; only tasks and goals can be released", id, it.Type)
}

// UnassignWork takes an item back from whoever holds it, as the stored holder, and keeps all else.
func (s *Service) UnassignWork(ctx context.Context, c Caller, id, reason string) error {
	if err := work.ValidateID(id); err != nil {
		return work.AppError(err)
	}
	if reason != "" {
		if err := work.ValidateText("REASON", reason); err != nil {
			return work.AppError(err)
		}
	}
	if err := s.permit(ctx, c, "unassign", id, workNeed("manage", id)); err != nil {
		return err
	}
	if c.IsAgent() {
		return rule("an agent cannot unassign; use work release for your own task")
	}
	it, err := s.work.Show(ctx, c.Actor, id)
	if err != nil {
		return work.AppError(err)
	}
	if it.Status == "closed" {
		return rule("%s is closed", id)
	}
	if it.Assignee == "" {
		return rule("%s is not held by anyone", id)
	}
	switch it.Type {
	case "task":
		if err := s.work.Release(ctx, it); err != nil {
			return work.AppError(err)
		}
		if err := s.setWorker(ctx, it, ""); err != nil {
			return err
		}
	case "epic":
		if err := s.releaseGoal(ctx, Owner.Actor, it, true); err != nil {
			return err
		}
	default:
		return rule("%s is a %s; only tasks and goals can be unassigned", id, it.Type)
	}
	if reason != "" {
		return work.AppError(s.work.Note(ctx, c.Actor, id, fmt.Sprintf("Unassigned from %s by %s: %s", it.Assignee, c.Actor, reason)))
	}
	return nil
}

// releaseGoalRow gives the goal back and clears the holder bd keeps for it.
func (s *Service) releaseGoalRow(ctx context.Context, ws string, goal work.Item, clear bool) error {
	if err := s.Release(ctx, ws, goal.ID); err != nil {
		return err
	}
	if clear {
		return s.clearLead(ctx, goal)
	}
	return nil
}

// clearLead clears the holder bd keeps for goal and its lead's grants.
func (s *Service) clearLead(ctx context.Context, goal work.Item) error {
	if err := s.work.SetAssignee(ctx, goal.ID, ""); err != nil {
		return work.AppError(err)
	}
	return s.setWorker(ctx, goal, "")
}

func (s *Service) releaseGoal(ctx context.Context, who string, it work.Item, clear bool) error {
	goal := it.ID
	a, err := s.store.ByGoal(ctx, goal)
	if errors.Is(err, ErrNotFound) {
		return rule("%s is not given to a workspace", goal)
	}
	if err != nil {
		return err
	}
	projects, err := s.projects.ByIDs(ctx, []string{a.ProjectID})
	if err != nil {
		return err
	}
	workspaces, err := s.roster.ByIDs(ctx, []string{a.WorkspaceID})
	if err != nil {
		return err
	}
	p, pok := projects[a.ProjectID]
	w, wok := workspaces[a.WorkspaceID]
	if !pok || !wok {
		return fmt.Errorf("goal %s has no project or workspace row", goal)
	}
	held, err := s.work.InProgress(ctx, who, p.Name)
	if err != nil {
		return work.AppError(err)
	}
	for _, it := range held {
		if strings.HasPrefix(it.ID, goal+".") {
			holder := it.Assignee
			if holder == "" {
				holder = "-"
			}
			return rule("task %s is held by %s; release it first", it.ID, holder)
		}
	}
	return s.releaseGoalRow(ctx, w.Name, it, clear)
}

func byID(list []work.Item) {
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
}

func (s *Service) Claims(ctx context.Context, ws string) (api.ClaimsResponse, error) {
	if err := checkName("workspace", ws); err != nil {
		return api.ClaimsResponse{}, err
	}
	goals, err := s.List(ctx, ws)
	if err != nil {
		return api.ClaimsResponse{}, err
	}
	all, err := s.work.InProgressAll(ctx)
	if err != nil {
		return api.ClaimsResponse{}, work.AppErrorFull(err)
	}
	out := api.ClaimsResponse{Held: map[string][]string{}, ReadyToMerge: []string{}}
	for _, it := range all {
		if name, ok := strings.CutPrefix(it.Assignee, ws+"."); ok {
			out.Held[name] = append(out.Held[name], it.ID)
		}
	}
	for _, ids := range out.Held {
		slices.Sort(ids)
	}
	if len(goals) == 0 {
		return out, nil
	}
	ready, err := s.work.ReadyToMerge(ctx)
	if err != nil {
		return api.ClaimsResponse{}, work.AppErrorFull(err)
	}
	byID(ready)
	for _, it := range ready {
		if work.InScope(it.ID, goals) {
			out.ReadyToMerge = append(out.ReadyToMerge, it.ID)
		}
	}
	return out, nil
}

func (s *Service) ReleaseAgent(ctx context.Context, ws, name string) error {
	if err := checkName("workspace", ws); err != nil {
		return err
	}
	if err := checkName("agent", name); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	held, err := s.work.HeldBy(ctx, ws+"."+name)
	if err != nil {
		return work.AppErrorFull(err)
	}
	byID(held)
	if err := refuseMarked(held); err != nil {
		return err
	}
	for _, it := range held {
		if err := s.work.Release(ctx, it); err != nil {
			return work.AppErrorFull(err)
		}
		if err := s.setWorker(ctx, it, ""); err != nil {
			return err
		}
	}
	// A goal it leads is open, so HeldBy does not list it: its lead is cleared and the goal stays given to
	// the workspace.
	open, err := s.work.OpenFull(ctx)
	if err != nil {
		return work.AppErrorFull(err)
	}
	byID(open)
	for _, it := range open {
		if it.Type == "epic" && it.Assignee == ws+"."+name {
			if err := s.clearLead(ctx, it); err != nil {
				return err
			}
		}
	}
	return nil
}

// refuseMarked stops a release before it frees anything when a task awaits approval.
func refuseMarked(held []work.Item) error {
	for _, it := range held {
		if it.Marked() {
			return work.AppError(work.MarkedRelease(it.ID))
		}
	}
	return nil
}

func (s *Service) ReleaseWorkspace(ctx context.Context, ws string) error {
	if err := checkName("workspace", ws); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	goals, err := s.List(ctx, ws)
	if err != nil {
		return err
	}
	agents, err := s.roster.ListAgents(ctx, ws)
	if err != nil {
		return err
	}
	if len(goals) > 0 || len(agents) > 0 {
		all, err := s.work.InProgressAll(ctx)
		if err != nil {
			return work.AppErrorFull(err)
		}
		byID(all)
		mine := slices.DeleteFunc(slices.Clone(all), func(it work.Item) bool { return !strings.HasPrefix(it.Assignee, ws+".") })
		if err := refuseMarked(mine); err != nil {
			return err
		}
		for _, it := range all {
			if strings.HasPrefix(it.Assignee, ws+".") {
				if err := s.work.Release(ctx, it); err != nil {
					return work.AppErrorFull(err)
				}
				if err := s.setWorker(ctx, it, ""); err != nil {
					return err
				}
			}
		}
	}
	slices.SortFunc(goals, func(a, b api.Goal) int { return strings.Compare(a.ID, b.ID) })
	for _, p := range goals {
		it, err := s.work.Show(ctx, Owner.Actor, p.ID)
		if err != nil {
			return fmt.Errorf("give back %s: %w", p.ID, work.AppError(err))
		}
		if err := s.releaseGoalRow(ctx, ws, it, it.Assignee != ""); err != nil {
			return fmt.Errorf("give back %s: %w", p.ID, err)
		}
	}
	return nil
}

func (s *Service) MarkStuck(ctx context.Context, ws, name, message string) ([]string, error) {
	if err := checkName("workspace", ws); err != nil {
		return nil, err
	}
	if err := checkName("agent", name); err != nil {
		return nil, err
	}
	held, err := s.work.HeldBy(ctx, ws+"."+name)
	if err != nil {
		return nil, work.AppErrorFull(err)
	}
	byID(held)
	tagged := []string{}
	for _, it := range held {
		if it.HasTag(work.TagStuck) {
			continue
		}
		if err := s.work.MarkStuck(ctx, it.ID, "stuck: "+message+" (agent "+name+")"); err != nil {
			return tagged, work.AppErrorFull(err)
		}
		tagged = append(tagged, it.ID)
	}
	return tagged, nil
}
