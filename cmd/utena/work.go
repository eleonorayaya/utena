package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

type caller struct {
	ws    string
	agent string
}

// addCaller registers the old identity flags -w and --as. They are hidden: the caller is
// the session (UTENA_WORKSPACE and UTENA_AGENT in an agent's pane, else the person), and
// a flag that names that same identity is only a warning (see resolveCaller).
func addCaller(cmd *cobra.Command, c *caller) {
	cmd.Flags().StringVarP(&c.ws, "w", "w", "", "no longer needed: the caller is the session")
	cmd.Flags().StringVar(&c.agent, "as", "", "no longer needed: the caller is the session")
	_ = cmd.Flags().MarkHidden("w")
	_ = cmd.Flags().MarkHidden("as")
}

func flagCaller(cmd *cobra.Command) caller {
	ws, _ := cmd.Flags().GetString("w")
	agent, _ := cmd.Flags().GetString("as")
	return caller{ws: ws, agent: agent}
}

type workCtx struct {
	client *api.Client
	lookup hostLookup
}

func newWork(stderr io.Writer, client *api.Client, lookup hostLookup) *cobra.Command {
	group := &cobra.Command{Use: "work", Short: "Create and follow the work of the projects"}
	groupOnly(group, stderr)
	e := workCtx{client: client, lookup: lookup}
	group.AddCommand(newWorkNew(e), newWorkLs(e), newWorkShow(e), newWorkBrief(e), newWorkWatch(e), newWorkNote(e), newWorkWait(e), newWorkPause(e), newWorkResume(e), newWorkTag(e), newWorkUntag(e), newWorkEdit(e), newWorkClose(e), newWorkCancel(e), newWorkDone(e), newWorkApprove(e), newWorkSendBack(e), newWorkMove(e), newWorkAssign(e), newWorkTake(e), newWorkRelease(e), newWorkUnassign(e))
	return group
}

func workUsage(cmd *cobra.Command, step, format string, args ...any) error {
	printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, fmt.Sprintf(format, args...))
	return &exitCodeError{code: exitcode.Usage}
}

const (
	envWorkspace = "UTENA_WORKSPACE"
	envAgent     = "UTENA_AGENT"
	envToken     = "UTENA_AGENT_TOKEN"
)

type identity struct {
	client *api.Client
	ws     string
	agent  string
}

func (id identity) isAgent() bool { return id.ws != "" }

// resolveCaller is the session identity: UTENA_WORKSPACE and UTENA_AGENT together, or
// neither (the person). The old -w and --as flags are accepted, and ignored, only when they
// name that same identity; naming anyone else is an error that says what to set instead.
func resolveCaller(cmd *cobra.Command, env environment, c caller) (caller, error) {
	hasW, hasAs := cmd.Flags().Changed("w"), cmd.Flags().Changed("as")
	if hasW != hasAs {
		return caller{}, errors.New("-w and --as go together, and neither is needed: the caller is the session")
	}
	session, err := sessionCaller(env)
	if err != nil {
		return caller{}, err
	}
	if hasW && c != session {
		who := "the person"
		if session.ws != "" {
			who = session.ws + "." + session.agent
		}
		return caller{}, fmt.Errorf("-w %s --as %s names another identity than this session's (%s): the caller is the session, so set %s=%s and %s=%s to act as that agent", c.ws, c.agent, who, envWorkspace, c.ws, envAgent, c.agent)
	}
	return session, nil
}

// sessionCaller is the agent named by UTENA_WORKSPACE and UTENA_AGENT, or the zero caller (the person) when neither is set.
func sessionCaller(env environment) (caller, error) {
	ws, agent := env.lookupValue(envWorkspace), env.lookupValue(envAgent)
	if ws == "" && agent == "" {
		return caller{}, nil
	}
	if ws == "" || agent == "" {
		return caller{}, fmt.Errorf("%s and %s go together: set both or neither", envWorkspace, envAgent)
	}
	if !api.CallerPattern().MatchString(ws) {
		return caller{}, fmt.Errorf("%s %q must match %s", envWorkspace, ws, api.CallerPattern())
	}
	if !api.CallerPattern().MatchString(agent) {
		return caller{}, fmt.Errorf("%s %q must match %s", envAgent, agent, api.CallerPattern())
	}
	return caller{ws: ws, agent: agent}, nil
}

func (e workCtx) identify(cmd *cobra.Command, step string, c caller) (identity, error) {
	who, err := resolveCaller(cmd, e.lookup.env, c)
	if err != nil {
		return identity{}, workUsage(cmd, step, "%v", err)
	}
	if cmd.Flags().Changed("w") {
		printf(cmd.ErrOrStderr(), "utena: -w and --as are no longer needed: you act as %s.%s from %s and %s\n", who.ws, who.agent, envWorkspace, envAgent)
	}
	if err := repoConfigured(cmd, e.client); err != nil {
		return identity{}, err
	}
	if who.ws == "" {
		return identity{client: e.client}, nil
	}
	return identity{client: e.client.As(who.ws, who.agent, e.lookup.env.agentToken(who.ws, who.agent)), ws: who.ws, agent: who.agent}, nil
}

// agentToken is the session's UTENA_AGENT_TOKEN when it is the token of agent ws.agent, and no token
// for anyone else: it proves the session's own agent only.
func (e environment) agentToken(ws, agent string) string {
	if e.lookupValue(envWorkspace) != ws || e.lookupValue(envAgent) != agent {
		return ""
	}
	return e.lookupValue(envToken)
}

func (e environment) lookupValue(name string) string {
	if e.lookup == nil {
		return ""
	}
	v, _ := e.lookup(name)
	return v
}

func validateIDs(cmd *cobra.Command, step string, ids ...string) error {
	for _, id := range ids {
		if err := api.ValidateItemID(id); err != nil {
			return workUsage(cmd, step, "%v", err)
		}
	}
	return nil
}

func validateTags(cmd *cobra.Command, step string, tags []string) error {
	for _, t := range tags {
		if err := api.ValidateTag(t); err != nil {
			return workUsage(cmd, step, "%v", err)
		}
	}
	return nil
}

func validateProject(cmd *cobra.Command, step, project string) error {
	if err := api.ValidateProjectName(project); err != nil {
		return workUsage(cmd, step, "-p: %v", err)
	}
	return nil
}

func newWorkNew(e workCtx) *cobra.Command {
	var c caller
	var project, parent, approver, description, acceptance string
	var after, tags, links []string
	cmd := &cobra.Command{
		Use:   "new TITLE (-p PROJECT [--after ID]... | --parent ID [--after ID]... [--tag TAG]...) [--approver P|none] [--link URL]... [--description TEXT] [--acceptance TEXT]",
		Short: "Make a goal in a project, or a task under a goal (a subtask under a task)",
		Args:  exactlyOne("TITLE"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "new"
			title := args[0]
			if err := api.ValidateText("TITLE", title); err != nil {
				return workUsage(cmd, step, "%v", err)
			}
			if err := validateTags(cmd, step, tags); err != nil {
				return err
			}
			if err := validateIDs(cmd, step, after...); err != nil {
				return err
			}
			if err := validateLinkFlags(cmd, step, links...); err != nil {
				return err
			}
			if err := validateBodyFlags(cmd, step, description, acceptance); err != nil {
				return err
			}
			if cmd.Flags().Changed("project") {
				if err := validateProject(cmd, step, project); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("approver") && approver != "none" && !validPrincipal(approver) {
				return workUsage(cmd, step, "--approver %q must be me, person:NAME, WORKSPACE.AGENT or none", approver)
			}
			if parent == "" {
				if len(tags) > 0 {
					return workUsage(cmd, step, "--tag goes with --parent")
				}
				if project == "" {
					return workUsage(cmd, step, "a goal needs -p PROJECT")
				}
			} else if err := validateIDs(cmd, step, parent); err != nil {
				return err
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			made, err := id.client.NewWork(cmd.Context(), api.NewWorkRequest{Title: title, Project: project, Parent: parent, After: after, Tags: tags, Approver: approver, Links: links, Description: description, Acceptance: acceptance})
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			printf(cmd.OutOrStdout(), "%s\n", made)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVarP(&project, "project", "p", "", "project of a new goal (or the parent's, as a check)")
	cmd.Flags().StringVar(&parent, "parent", "", "make a task under this goal, or a subtask under this task")
	cmd.Flags().StringArrayVar(&after, "after", nil, "the goal or task waits for this item (repeatable)")
	cmd.Flags().StringArrayVar(&tags, "tag", nil, "a tag for the task (repeatable)")
	cmd.Flags().StringVar(&approver, "approver", "", "who approves it when done: me (the default), person:NAME, WORKSPACE.AGENT or none")
	cmd.Flags().StringArrayVar(&links, "link", nil, "an http or https link to keep on the item (repeatable)")
	cmd.Flags().StringVar(&description, "description", "", "what the item is and what it needs (several lines, up to 8000 bytes)")
	cmd.Flags().StringVar(&acceptance, "acceptance", "", "what done looks like, for the approver to check (several lines, up to 8000 bytes)")
	return cmd
}

// validateBodyFlags checks --description and --acceptance when they are given.
func validateBodyFlags(cmd *cobra.Command, step, description, acceptance string) error {
	for _, f := range []struct{ flag, what, text string }{{"description", "DESCRIPTION", description}, {"acceptance", "ACCEPTANCE", acceptance}} {
		if cmd.Flags().Changed(f.flag) {
			if err := api.ValidateBody(f.what, f.text); err != nil {
				return workUsage(cmd, step, "--%s: %v", f.flag, err)
			}
		}
	}
	return nil
}

// printBody prints a description or acceptance text as a block, each line indented by indent.
func printBody(out io.Writer, indent, label, text string) {
	if text == "" {
		return
	}
	printf(out, "%s%s:\n", indent, label)
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		printf(out, "%s  %s\n", indent, line)
	}
}

func printTime(out io.Writer, label string, at *time.Time, now time.Time) {
	if at != nil {
		printf(out, "%s: %s\n", label, age(now.Sub(*at)))
	}
}

func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d m ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%d d ago", int(d/(24*time.Hour)))
}

func holder(it api.WorkItem) string {
	if it.Assignee == "" {
		return "-"
	}
	return it.Assignee
}

func joinOrDash(list []string) string {
	if len(list) == 0 {
		return "-"
	}
	return strings.Join(list, ",")
}

type workFilter struct {
	project string
	tags    []string
	state   string
	creator string
	mine    bool
	// assignee and approver are me, person:NAME or WS.NAME; done is --state done.
	assignee string
	approver string
	done     bool
	// ready, blocked, closed and all are what state says; the flags of the same names are hidden aliases of it.
	ready   bool
	blocked bool
	closed  bool
	all     bool
	// watch is set by work watch, which has no "all".
	watch bool
}

var workStates = []string{"open", "ready", "blocked", "closed", "done", "all"}

func (f workFilter) allowedStates() []string {
	if f.watch {
		return slices.DeleteFunc(slices.Clone(workStates), func(s string) bool { return s == "all" })
	}
	return workStates
}

func validPrincipal(p string) bool {
	if p == "me" {
		return true
	}
	if name, ok := strings.CutPrefix(p, "person:"); ok {
		return api.PersonPattern().MatchString(name)
	}
	ws, agent, ok := strings.Cut(p, ".")
	return ok && api.CallerPattern().MatchString(ws) && api.CallerPattern().MatchString(agent)
}

func (f *workFilter) addFlags(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.project, "project", "p", "", "only items of this project")
	cmd.Flags().StringArrayVar(&f.tags, "tag", nil, "only items with this tag (repeatable)")
	cmd.Flags().StringVar(&f.state, "state", "", "only items in this state: open (the default), ready, blocked, closed, done (awaiting approval) or all")
	cmd.Flags().StringVar(&f.creator, "creator", "", "only items created by this principal: me, person:NAME or WS.NAME")
	cmd.Flags().StringVar(&f.assignee, "assignee", "", "only items held by this principal: me, person:NAME or WS.NAME")
	cmd.Flags().StringVar(&f.approver, "approver", "", "only items this principal approves: me, person:NAME or WS.NAME")
	cmd.Flags().BoolVar(&f.ready, "ready", false, "renamed --state ready")
	cmd.Flags().BoolVar(&f.blocked, "blocked", false, "renamed --state blocked")
	hideRenamedFlag(cmd, "ready")
	hideRenamedFlag(cmd, "blocked")
	cmd.Flags().BoolVar(&f.mine, "mine", false, "with --state ready: the ready tasks the caller could take; alone, renamed --assignee me")
}

// resolveState turns --state into the four booleans the rest reads, or, for a renamed flag
// (--ready, --blocked, --closed, --all), warns and keeps its boolean. Both together exit 2.
func (f *workFilter) resolveState(cmd *cobra.Command, step string) error {
	var old []string
	for _, name := range []string{"ready", "blocked", "closed", "all"} {
		if cmd.Flags().Lookup(name) != nil && cmd.Flags().Changed(name) {
			old = append(old, name)
		}
	}
	if !cmd.Flags().Changed("state") {
		for _, name := range old {
			warnRenamed(cmd, "--"+name, "--state "+name)
		}
		return nil
	}
	if len(old) > 0 {
		return workUsage(cmd, step, "--%s is now --state %s: give only --state", old[0], old[0])
	}
	if !slices.Contains(f.allowedStates(), f.state) {
		return workUsage(cmd, step, "--state %q must be one of %s", f.state, strings.Join(f.allowedStates(), ", "))
	}
	f.ready, f.blocked, f.closed, f.all, f.done = f.state == "ready", f.state == "blocked", f.state == "closed", f.state == "all", f.state == "done"
	return nil
}

func (f *workFilter) validate(cmd *cobra.Command, step string) error {
	if err := f.resolveState(cmd, step); err != nil {
		return err
	}
	if cmd.Flags().Changed("creator") && f.creator == "" {
		return workUsage(cmd, step, "--creator needs a NAME")
	}
	for _, p := range []struct{ flag, value string }{{"creator", f.creator}, {"assignee", f.assignee}, {"approver", f.approver}} {
		if cmd.Flags().Changed(p.flag) && !validPrincipal(p.value) {
			return workUsage(cmd, step, "--%s %q must be me, person:NAME or WORKSPACE.AGENT", p.flag, p.value)
		}
	}
	if f.assignee != "" && (f.ready || f.blocked) {
		return workUsage(cmd, step, "--assignee does not go with --state ready or blocked")
	}
	if (f.approver != "" || f.done) && (f.ready || f.blocked) {
		return workUsage(cmd, step, "--approver and --state done do not go with --state ready or blocked")
	}
	kinds := 0
	for _, b := range []bool{f.ready || f.mine, f.blocked, f.closed} {
		if b {
			kinds++
		}
	}
	if kinds > 1 {
		return workUsage(cmd, step, "--state ready, blocked and closed, and --mine exclude each other; --mine --state ready is the one pair that combines")
	}
	if f.mine && !f.ready {
		if f.assignee != "" {
			return workUsage(cmd, step, "--mine is --assignee me: give only --assignee")
		}
		warnRenamed(cmd, "--mine", "--assignee me")
		f.mine, f.assignee = false, "me"
	}
	if cmd.Flags().Changed("project") {
		if err := validateProject(cmd, step, f.project); err != nil {
			return err
		}
	}
	return validateTags(cmd, step, f.tags)
}

func (f workFilter) tree() bool {
	return !f.ready && !f.blocked && !f.mine && !f.closed && !f.done && f.creator == "" && f.assignee == "" && f.approver == ""
}

func (f workFilter) scoped() bool { return (!f.mine && f.assignee == "") || f.ready }

func (f workFilter) query() api.WorkQuery {
	return api.WorkQuery{Project: f.project, Tags: f.tags, Ready: f.ready, Blocked: f.blocked, Mine: f.mine, Assignee: f.assignee, Approver: f.approver, Creator: f.creator, Done: f.done}
}

const allTasksClosedMarker = "all tasks closed"

// titleOf is the title with the marker of an open goal whose tasks are all closed.
func titleOf(it api.WorkItem) string {
	if it.TasksClosed {
		return it.Title + " [" + allTasksClosedMarker + "]"
	}
	return it.Title
}

func workCells(it api.WorkItem) []string {
	return []string{it.ID, it.Type, it.Status, holder(it), joinOrDash(it.Projects), titleOf(it)}
}

func newWorkLs(e workCtx) *cobra.Command {
	var c caller
	var f workFilter
	var asJSON, signOff bool
	cmd := &cobra.Command{
		Use:   "ls [-p PROJECT] [--tag TAG]... [--state open|ready|blocked|closed|done|all] [--assignee P] [--approver P] [--creator P]",
		Short: "List work as a tree, or the filtered items as a table",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("ls takes no ID; use work show ID")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			const step = "ls"
			if signOff {
				return workUsage(cmd, step, "--sign-off is gone: use work ls --approver me --state done")
			}
			if err := f.validate(cmd, step); err != nil {
				return err
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			q := f.query()
			q.All = f.all || f.closed
			list, err := id.client.ListWork(cmd.Context(), q)
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			capped := len(list.Items) >= api.WorkListLimit
			list.Items = slices.DeleteFunc(list.Items, func(it api.WorkItem) bool {
				return f.closed && it.Status != "closed"
			})
			if id.isAgent() && f.scoped() {
				printf(cmd.ErrOrStderr(), "utena: work ls: showing the goals given to workspace %s and the tasks held by or awaiting approval of %s\n", id.ws, id.ws+"."+id.agent)
			}
			if list.NoGoals {
				printf(cmd.ErrOrStderr(), "utena: work ls: no goals are given to workspace %s\n", id.ws)
			}
			if asJSON {
				if list.Items == nil {
					list.Items = []api.WorkItem{}
				}
				if list.WaitingOn == nil {
					list.WaitingOn = []api.WorkItem{}
				}
				printJSON(cmd.OutOrStdout(), list)
			} else if f.tree() {
				printWorkTree(cmd.OutOrStdout(), list)
			} else {
				rows := make([][]string, 0, len(list.Items))
				for _, it := range list.Items {
					rows = append(rows, workCells(it))
				}
				printTable(cmd.OutOrStdout(), []string{"ID", "TYPE", "STATUS", "HOLDER", "PROJECT", "TITLE"}, rows)
			}
			if capped {
				printf(cmd.ErrOrStderr(), "utena: work ls: showing the first %d items\n", api.WorkListLimit)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	f.addFlags(cmd)
	cmd.Flags().BoolVar(&f.all, "all", false, "renamed --state all")
	hideRenamedFlag(cmd, "all")
	cmd.Flags().BoolVar(&signOff, "sign-off", false, "gone: use --approver me --state done")
	hideRenamedFlag(cmd, "sign-off")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newWorkShow(e workCtx) *cobra.Command {
	var c caller
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show ID",
		Short: "Show one item with its tasks",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "show"
			if err := validateIDs(cmd, step, args[0]); err != nil {
				return err
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			return showItem(cmd, id.client, e.lookup.env.clock(), args[0], asJSON)
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of text")
	return cmd
}

func showItem(cmd *cobra.Command, client *api.Client, clock func() time.Time, id string, asJSON bool) error {
	var artifacts []api.Artifact
	var listErr error
	listed := make(chan struct{})
	go func() {
		defer close(listed)
		artifacts, listErr = client.ListArtifacts(cmd.Context(), id)
	}()
	shown, err := client.ShowWork(cmd.Context(), id)
	<-listed
	if err == nil {
		err = listErr
	}
	if err != nil {
		return repoFail(cmd, "work show", err)
	}
	out := cmd.OutOrStdout()
	if asJSON {
		if shown.Tasks == nil {
			shown.Tasks = []api.WorkItem{}
		}
		if shown.WaitingOn == nil {
			shown.WaitingOn = []api.WorkItem{}
		}
		if artifacts == nil {
			artifacts = []api.Artifact{}
		}
		printJSON(out, struct {
			api.WorkShowResponse
			Artifacts []api.Artifact `json:"artifacts"`
		}{shown, artifacts})
		return nil
	}
	it := shown.Item
	printf(out, "%s\t%s\n", it.ID, it.Title)
	printf(out, "type: %s\n", it.Type)
	printf(out, "project: %s\n", joinOrDash(it.Projects))
	printf(out, "status: %s\n", it.Status)
	printf(out, "state: %s\n", showState(shown))
	if it.CloseReason != "" {
		lines := strings.Split(it.CloseReason, "\n")
		if len(lines) == 1 {
			printf(out, "close reason: %s\n", it.CloseReason)
		} else {
			printf(out, "close reason:\n")
			for _, line := range lines {
				printf(out, "  %s\n", line)
			}
		}
	}
	now := clock()
	printTime(out, "created", it.CreatedAt, now)
	printTime(out, "updated", it.UpdatedAt, now)
	printTime(out, "closed", it.ClosedAt, now)
	if it.Approver != "" {
		suffix := ""
		if it.ApproverDefault {
			suffix = " (creator)"
		}
		printf(out, "approver: %s%s\n", it.Approver, suffix)
	}
	if it.Done {
		printf(out, "awaiting approval by %s\n", it.Approver)
	}
	if it.TasksClosed {
		printf(out, "%s\n", allTasksClosedMarker)
	}
	printPaused(out, shown.WaitingOn)
	printf(out, "holder: %s\n", holder(it))
	printf(out, "tags: %s\n", joinOrDash(it.Tags))
	printLinks(out, it.Links)
	if it.Parent != "" {
		printf(out, "parent: %s\n", it.Parent)
	}
	if len(it.After) > 0 {
		titles := make(map[string]string, len(shown.WaitingOn))
		for _, w := range shown.WaitingOn {
			titles[w.ID] = waitLabel(w)
		}
		after := make([]string, len(it.After))
		for i, a := range it.After {
			after[i] = a
			if title, ok := titles[a]; ok {
				after[i] = a + " (" + title + ")"
			}
		}
		printf(out, "after: %s\n", strings.Join(after, ", "))
	}
	printBody(out, "", "description", it.Description)
	printBody(out, "", "acceptance", it.Acceptance)
	if it.Notes != "" {
		printf(out, "notes:\n")
		for i, line := range api.NoteLines(it.Notes) {
			printf(out, "  %d. %s\n", i+1, line)
		}
	}
	printArtifacts(out, artifacts, now)
	if len(shown.Tasks) > 0 {
		printf(out, "tasks:\n")
		rows := make([][]string, 0, len(shown.Tasks))
		for _, k := range shown.Tasks {
			rows = append(rows, []string{k.ID, k.Status, holder(k), k.Title})
		}
		printTable(out, []string{"ID", "STATUS", "HOLDER", "TITLE"}, rows)
	}
	return nil
}

func newWorkBrief(e workCtx) *cobra.Command {
	var c caller
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "brief ID",
		Short: "Show an item with the items it follows: its goal, parents and after items, in full",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "brief"
			if err := validateIDs(cmd, step, args[0]); err != nil {
				return err
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			brief, err := id.client.BriefWork(cmd.Context(), args[0])
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			if asJSON {
				if brief.Linked == nil {
					brief.Linked = []api.LinkedItem{}
				}
				printJSON(cmd.OutOrStdout(), brief)
				return nil
			}
			printBrief(cmd.OutOrStdout(), brief)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of text")
	return cmd
}

func newWorkWait(e workCtx) *cobra.Command {
	var c caller
	var link string
	var signOff bool
	cmd := &cobra.Command{
		Use:   "wait ID TEXT [--link LINK]",
		Short: "Make a task wait for something outside utena",
		Args:  exactlyTwo("ID", "TEXT"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "wait"
			if signOff {
				return workUsage(cmd, step, "--sign-off is gone: attach the doc with artifact new TASK PATH, then run work done TASK")
			}
			if err := validateIDs(cmd, step, args[0]); err != nil {
				return err
			}
			if err := api.ValidateText("TEXT", args[1]); err != nil {
				return workUsage(cmd, step, "%v", err)
			}
			if cmd.Flags().Changed("link") {
				if err := api.ValidateText("LINK", link); err != nil {
					return workUsage(cmd, step, "%v", err)
				}
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			gate, err := id.client.WaitWork(cmd.Context(), args[0], api.WorkWaitRequest{Text: args[1], Link: link})
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			printf(cmd.OutOrStdout(), "%s\n", gate)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&link, "link", "", "a link or reference for the wait, shown as given")
	cmd.Flags().BoolVar(&signOff, "sign-off", false, "gone: attach the doc, then work done")
	hideRenamedFlag(cmd, "sign-off")
	return cmd
}

func newWorkNote(e workCtx) *cobra.Command {
	var c caller
	var edit, rm int
	cmd := &cobra.Command{
		Use:   "note ID TEXT | note ID --edit N TEXT | note ID --rm N",
		Short: "Add a note to an item, or replace or remove one by its number in work show",
		Args: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("edit") && cmd.Flags().Changed("rm") {
				return errors.New("--edit and --rm cannot be used together")
			}
			if cmd.Flags().Changed("rm") {
				return exactlyOne("ID")(cmd, args)
			}
			return exactlyTwo("ID", "TEXT")(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			editing, removing := cmd.Flags().Changed("edit"), cmd.Flags().Changed("rm")
			return e.simple(cmd, "note", c, args[0], func(ctx context.Context, client *api.Client) error {
				switch {
				case editing:
					return client.EditWorkNote(ctx, args[0], edit, args[1])
				case removing:
					return client.RemoveWorkNote(ctx, args[0], rm)
				}
				return client.AddWorkNote(ctx, args[0], args[1])
			}, func() error {
				if (editing && edit < 1) || (removing && rm < 1) {
					return workUsage(cmd, "note", "the note number starts at 1, as work show numbers the notes")
				}
				if removing {
					return nil
				}
				if err := api.ValidateText("TEXT", args[1]); err != nil {
					return workUsage(cmd, "note", "%v", err)
				}
				return nil
			})
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().IntVar(&edit, "edit", 0, "replace note N (its number in work show) with TEXT")
	cmd.Flags().IntVar(&rm, "rm", 0, "remove note N (its number in work show)")
	return cmd
}

func newWorkTag(e workCtx) *cobra.Command {
	var c caller
	var remove bool
	cmd := &cobra.Command{
		Use:   "tag ID TAG... [--rm]",
		Short: "Add tags to an item, or remove them",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 2 {
				return errors.New("an ID and at least one TAG are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.simple(cmd, "tag", c, args[0], func(ctx context.Context, client *api.Client) error {
				if !remove {
					return client.AddWorkTags(ctx, args[0], args[1:])
				}
				for _, tag := range args[1:] {
					if err := client.RemoveWorkTag(ctx, args[0], tag); err != nil {
						return err
					}
				}
				return nil
			}, func() error { return validateTags(cmd, "tag", args[1:]) })
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().BoolVar(&remove, "rm", false, "remove the tags instead of adding them")
	return cmd
}

func newWorkUntag(e workCtx) *cobra.Command {
	c := newWorkTag(e)
	c.Use = "untag ID TAG..."
	c.Short = "Remove tags from an item (same as tag --rm)"
	c.Hidden = true
	run := c.RunE
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if err := cmd.Flags().Set("rm", "true"); err != nil {
			return err
		}
		return run(cmd, args)
	}
	return c
}

func newWorkEdit(e workCtx) *cobra.Command {
	var c caller
	var title, description, acceptance string
	var after, noAfter, links, noLinks []string
	cmd := &cobra.Command{
		Use:   "edit ID [--title TITLE] [--description TEXT] [--acceptance TEXT] [--after ID]... [--no-after ID]... [--link URL]... [--no-link URL]...",
		Short: "Change the title, description or acceptance text of an item, what a task waits for, or its links",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "edit"
			hasTitle := cmd.Flags().Changed("title")
			hasDescription := cmd.Flags().Changed("description")
			hasAcceptance := cmd.Flags().Changed("acceptance")
			return e.simple(cmd, step, c, args[0], func(ctx context.Context, client *api.Client) error {
				for _, dep := range noAfter {
					if err := client.RemoveWorkAfter(ctx, args[0], dep); err != nil {
						return err
					}
				}
				if len(after) > 0 {
					if err := client.AddWorkAfter(ctx, args[0], after); err != nil {
						return err
					}
				}
				if len(links) > 0 || len(noLinks) > 0 {
					if err := client.EditWorkLinks(ctx, args[0], api.WorkLinksRequest{Add: links, Remove: noLinks}); err != nil {
						return err
					}
				}
				if hasDescription || hasAcceptance {
					var req api.WorkTextRequest
					if hasDescription {
						req.Description = &description
					}
					if hasAcceptance {
						req.Acceptance = &acceptance
					}
					if err := client.SetWorkText(ctx, args[0], req); err != nil {
						return err
					}
				}
				if hasTitle {
					return client.RetitleWork(ctx, args[0], title)
				}
				return nil
			}, func() error {
				if !hasTitle && !hasDescription && !hasAcceptance && len(after) == 0 && len(noAfter) == 0 && len(links) == 0 && len(noLinks) == 0 {
					return workUsage(cmd, step, "at least one of --title, --description, --acceptance, --after, --no-after, --link and --no-link is required")
				}
				if err := validateBodyFlags(cmd, step, description, acceptance); err != nil {
					return err
				}
				if err := validateLinkFlags(cmd, step, slices.Concat(links, noLinks)...); err != nil {
					return err
				}
				if hasTitle {
					if err := api.ValidateText("TITLE", title); err != nil {
						return workUsage(cmd, step, "%v", err)
					}
				}
				return validateIDs(cmd, step, slices.Concat(after, noAfter)...)
			})
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&title, "title", "", "the new title")
	cmd.Flags().StringVar(&description, "description", "", "the new description (several lines, up to 8000 bytes)")
	cmd.Flags().StringVar(&acceptance, "acceptance", "", "the new acceptance text (several lines, up to 8000 bytes)")
	cmd.Flags().StringArrayVar(&after, "after", nil, "make the goal or task wait for this item (repeatable)")
	cmd.Flags().StringArrayVar(&noAfter, "no-after", nil, "stop the goal or task waiting for this item (repeatable)")
	cmd.Flags().StringArrayVar(&links, "link", nil, "add an http or https link to the item (repeatable)")
	cmd.Flags().StringArrayVar(&noLinks, "no-link", nil, "remove this link from the item (repeatable)")
	return cmd
}

func newWorkClose(e workCtx) *cobra.Command {
	var c caller
	var reason, answer string
	var force bool
	cmd := &cobra.Command{
		Use:   "close ID [--reason TEXT] [--force]",
		Short: "Close an item, or with --force cancel a held or blocked task",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("answer") {
				return workUsage(cmd, "close", "--answer is gone: use work approve ID, or work send-back ID --reason TEXT")
			}
			printf(cmd.ErrOrStderr(), "utena: work close is deprecated: use work done, then work approve\n")
			return e.simple(cmd, "close", c, args[0], func(ctx context.Context, client *api.Client) error {
				return client.CloseWork(ctx, args[0], reason, force)
			}, func() error {
				if cmd.Flags().Changed("reason") {
					if err := api.ValidateText("REASON", reason); err != nil {
						return workUsage(cmd, "close", "%v", err)
					}
				}
				return nil
			})
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&reason, "reason", "", "why it is closed")
	cmd.Flags().BoolVar(&force, "force", false, "close a held or blocked task anyway (a person only)")
	cmd.Flags().StringVar(&answer, "answer", "", "gone: use work approve or work send-back")
	hideRenamedFlag(cmd, "answer")
	return cmd
}

func newWorkCancel(e workCtx) *cobra.Command {
	var c caller
	var reason string
	cmd := &cobra.Command{
		Use:   "cancel ID [--reason TEXT]",
		Short: "Cancel a task that is held or blocked, closing it without approval",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.simple(cmd, "cancel", c, args[0], func(ctx context.Context, client *api.Client) error {
				return client.CancelWork(ctx, args[0], reason)
			}, func() error {
				if cmd.Flags().Changed("reason") {
					if err := api.ValidateText("REASON", reason); err != nil {
						return workUsage(cmd, "cancel", "%v", err)
					}
				}
				return nil
			})
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&reason, "reason", "", "why it is cancelled")
	return markDestructive(cmd)
}

func newWorkFeedback(e workCtx, verb, short string, required bool, call func(*api.Client) func(context.Context, string, string) error) *cobra.Command {
	var c caller
	var reason string
	use := verb + " ID [--reason TEXT]"
	if required {
		use = verb + " ID --reason TEXT"
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.simple(cmd, verb, c, args[0], func(ctx context.Context, client *api.Client) error {
				return call(client)(ctx, args[0], reason)
			}, func() error {
				if required && !cmd.Flags().Changed("reason") {
					return workUsage(cmd, verb, "--reason TEXT is required")
				}
				if cmd.Flags().Changed("reason") {
					if err := api.ValidateFeedback("REASON", reason); err != nil {
						return workUsage(cmd, verb, "%v", err)
					}
				}
				return nil
			})
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&reason, "reason", "", "why")
	return cmd
}

func newWorkDone(e workCtx) *cobra.Command {
	return newWorkFeedback(e, "done", "Mark your item done: a goal closes, a task closes or waits for its approver", false, func(c *api.Client) func(context.Context, string, string) error {
		return func(ctx context.Context, id, reason string) error {
			if err := e.captureDiffs(ctx, c, id); err != nil {
				return err
			}
			return c.DoneWork(ctx, id, reason)
		}
	})
}

func newWorkApprove(e workCtx) *cobra.Command {
	return newWorkFeedback(e, "approve", "Approve a done item: it closes", false, func(c *api.Client) func(context.Context, string, string) error { return c.ApproveWork })
}

func newWorkSendBack(e workCtx) *cobra.Command {
	return newWorkFeedback(e, "send-back", "Send a done item back to its assignee, with the reason", true, func(c *api.Client) func(context.Context, string, string) error { return c.SendBackWork })
}

func (e workCtx) simple(cmd *cobra.Command, step string, c caller, id string, do func(context.Context, *api.Client) error, check func() error) error {
	if err := validateIDs(cmd, step, id); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	who, err := e.identify(cmd, step, c)
	if err != nil {
		return err
	}
	if err := do(cmd.Context(), who.client); err != nil {
		return repoFail(cmd, "work "+step, err)
	}
	return nil
}

func newWorkMove(e workCtx) *cobra.Command {
	var c caller
	var project string
	cmd := &cobra.Command{
		Use:   "move ID -p PROJECT",
		Short: "Move a goal and all its tasks to another project",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "move"
			if err := validateIDs(cmd, step, args[0]); err != nil {
				return err
			}
			if project == "" {
				return workUsage(cmd, step, "-p PROJECT is required")
			}
			if err := validateProject(cmd, step, project); err != nil {
				return err
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			if err := id.client.MoveWork(cmd.Context(), args[0], project); err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVarP(&project, "project", "p", "", "the project to move the goal to")
	return markDestructive(cmd)
}

func newWorkAssign(e workCtx) *cobra.Command {
	var ws, to string
	cmd := &cobra.Command{
		Use:   "assign ID PRINCIPAL",
		Short: "Give a goal to an agent's workspace, or a task to an agent or a person: WS.NAME, person:NAME or me",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 1 || len(args) > 2 {
				return errors.New("an ID and a PRINCIPAL (WS.NAME, person:NAME or me) are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "assign"
			if err := validateIDs(cmd, step, args[0]); err != nil {
				return err
			}
			old := cmd.Flags().Changed("to") || cmd.Flags().Changed("w")
			if old == (len(args) == 2 && !cmd.Flags().Changed("w")) {
				if old {
					return workUsage(cmd, step, "give PRINCIPAL, or the old -w and --to flags, not both")
				}
				return workUsage(cmd, step, "a PRINCIPAL is required: WS.NAME, person:NAME or me")
			}
			var person, agent string
			if old {
				if cmd.Flags().Changed("to") == cmd.Flags().Changed("w") {
					return workUsage(cmd, step, "exactly one of -w and --to is required")
				}
				if cmd.Flags().Changed("to") {
					if len(args) == 2 {
						return workUsage(cmd, step, "--to takes no agent NAME")
					}
					if to != "me" && to != "owner" && !api.PersonPattern().MatchString(to) {
						return workUsage(cmd, step, "--to %q must be me, owner or match %s", to, api.PersonPattern())
					}
					person = to
					warnRenamed(cmd, "--to "+to, "work assign ID person:NAME")
				} else {
					if !api.CallerPattern().MatchString(ws) {
						return workUsage(cmd, step, "-w %q must match %s", ws, api.CallerPattern())
					}
					if len(args) == 2 {
						agent = args[1]
						if !api.CallerPattern().MatchString(agent) {
							return workUsage(cmd, step, "NAME %q must match %s", agent, api.CallerPattern())
						}
					}
					warnRenamed(cmd, "-w WS [NAME]", "work assign ID WS[.NAME]")
				}
			} else {
				p := args[1]
				switch name, isPerson := strings.CutPrefix(p, "person:"); {
				case p == "me":
					person = "me"
				case isPerson:
					if !api.PersonPattern().MatchString(name) {
						return workUsage(cmd, step, "PRINCIPAL %q must be me, person:NAME or WS.NAME", p)
					}
					person = name
				default:
					var ok bool
					ws, agent, ok = strings.Cut(p, ".")
					if !ok || !api.CallerPattern().MatchString(ws) || !api.CallerPattern().MatchString(agent) {
						return workUsage(cmd, step, "PRINCIPAL %q must be me, person:NAME or WS.NAME", p)
					}
				}
			}
			// The session identity goes along as in every other verb, so the server checks the agent in the pane,
			// not the person. The old -w here names the target, not the caller, so resolveCaller and identify,
			// which read -w as the caller, are not used: the session comes from the environment alone.
			sws, sagent := e.lookup.env.lookupValue(envWorkspace), e.lookup.env.lookupValue(envAgent)
			if (sws == "") != (sagent == "") {
				return workUsage(cmd, step, "%s and %s go together: set both or neither", envWorkspace, envAgent)
			}
			if sws != "" && (!api.CallerPattern().MatchString(sws) || !api.CallerPattern().MatchString(sagent)) {
				return workUsage(cmd, step, "%s %q and %s %q must match %s", envWorkspace, sws, envAgent, sagent, api.CallerPattern())
			}
			if err := repoConfigured(cmd, e.client); err != nil {
				return err
			}
			client := e.client
			if sws != "" {
				client = client.As(sws, sagent, e.lookup.env.agentToken(sws, sagent))
			}
			var err error
			if person != "" {
				err = client.AssignWorkToPerson(cmd.Context(), args[0], person)
			} else {
				err = client.AssignWork(cmd.Context(), args[0], ws, agent)
			}
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "renamed: give PRINCIPAL WS.NAME")
	cmd.Flags().StringVar(&to, "to", "", "renamed: give PRINCIPAL person:NAME")
	hideRenamedFlag(cmd, "w")
	hideRenamedFlag(cmd, "to")
	return cmd
}

func newWorkTake(e workCtx) *cobra.Command {
	var c caller
	cmd := &cobra.Command{
		Use:   "take [ID]",
		Short: "Claim a ready task: the one given, or the next one of the agent's tags",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("at most one ID is allowed")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "take"
			if len(args) == 1 {
				if err := validateIDs(cmd, step, args[0]); err != nil {
					return err
				}
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				it, err := id.client.TakeWork(cmd.Context(), args[0])
				if err != nil {
					return repoFail(cmd, "work "+step, err)
				}
				printf(cmd.OutOrStdout(), "%s\t%s\n", it.ID, it.Title)
				return nil
			}
			if !id.isAgent() {
				return workUsage(cmd, step, "without an ID the caller must be an agent: set UTENA_WORKSPACE and UTENA_AGENT")
			}
			taken, err := id.client.TakeNextWork(cmd.Context())
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			if len(taken) == 0 {
				printf(cmd.ErrOrStderr(), "utena: work take: nothing ready\n")
				return nil
			}
			for _, it := range taken {
				printf(cmd.OutOrStdout(), "%s\t%s\n", it.ID, it.Title)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	return cmd
}

func newWorkRelease(e workCtx) *cobra.Command {
	var c caller
	cmd := &cobra.Command{
		Use:   "release ID",
		Short: "Give a task back, or take a goal back from its workspace",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.simple(cmd, "release", c, args[0], func(ctx context.Context, client *api.Client) error {
				return client.ReleaseWork(ctx, args[0])
			}, func() error { return nil })
		},
	}
	addCaller(cmd, &c)
	return cmd
}
