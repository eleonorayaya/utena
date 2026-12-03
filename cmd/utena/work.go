package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/work"
)

var callerPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type caller struct {
	ws    string
	agent string
}

func addCaller(cmd *cobra.Command, c *caller) {
	cmd.Flags().StringVarP(&c.ws, "w", "w", "", "workspace of the calling agent (with --as)")
	cmd.Flags().StringVar(&c.agent, "as", "", "name of the calling agent (with -w)")
}

type workCtx struct {
	client *api.Client
	lookup hostLookup
	source workSource
}

func newWork(stderr io.Writer, client *api.Client, lookup hostLookup, source workSource) *cobra.Command {
	group := &cobra.Command{Use: "work", Short: "Create and follow the work of the projects"}
	groupOnly(group, stderr)
	e := workCtx{client: client, lookup: lookup, source: source}
	group.AddCommand(newWorkNew(e), newWorkLs(e), newWorkNote(e), newWorkTag(e), newWorkClose(e), newWorkMove(e), newWorkAssign(e), newWorkTake(e), newWorkRelease(e))
	return group
}

func workUsage(cmd *cobra.Command, step, format string, args ...any) error {
	printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, fmt.Sprintf(format, args...))
	return &exitCodeError{code: exitcode.Usage}
}

const (
	envWorkspace = "UTENA_WORKSPACE"
	envAgent     = "UTENA_AGENT"
)

type identity struct {
	actor string
	ws    string
	agent string
	tags  []string
}

func (id identity) isAgent() bool { return id.ws != "" }

func (e workCtx) actor(cmd *cobra.Command, step string, c caller) (string, error) {
	id, err := e.identify(cmd, step, c)
	return id.actor, err
}

func (e workCtx) identify(cmd *cobra.Command, step string, c caller) (identity, error) {
	hasW, hasAs := cmd.Flags().Changed("w"), cmd.Flags().Changed("as")
	wName, aName := "-w", "--as"
	if !hasW && !hasAs {
		ws, agent := e.lookup.env.lookupValue(envWorkspace), e.lookup.env.lookupValue(envAgent)
		if ws == "" && agent == "" {
			return identity{actor: "owner"}, nil
		}
		if ws == "" || agent == "" {
			return identity{}, workUsage(cmd, step, "%s and %s go together: set both or neither", envWorkspace, envAgent)
		}
		c = caller{ws: ws, agent: agent}
		wName, aName = envWorkspace, envAgent
	} else if hasW != hasAs {
		return identity{}, workUsage(cmd, step, "-w and --as go together: give both or neither")
	}
	if !callerPattern.MatchString(c.ws) {
		return identity{}, workUsage(cmd, step, "%s %q must match %s", wName, c.ws, callerPattern)
	}
	if !callerPattern.MatchString(c.agent) {
		return identity{}, workUsage(cmd, step, "%s %q must match %s", aName, c.agent, callerPattern)
	}
	if err := repoConfigured(cmd, e.client); err != nil {
		return identity{}, err
	}
	missing := fmt.Sprintf("agent %s is not in workspace %s on the utena server", c.agent, c.ws)
	agents, err := e.client.ListAgents(cmd.Context(), c.ws)
	if err != nil {
		if notFound(err) {
			printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, missing)
			return identity{}, &exitCodeError{code: repoExitNotFound}
		}
		return identity{}, repoFail(cmd, "work "+step, err)
	}
	for _, a := range agents {
		if a.Name == c.agent {
			return identity{actor: c.ws + "." + c.agent, ws: c.ws, agent: c.agent, tags: a.Tags}, nil
		}
	}
	printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, missing)
	return identity{}, &exitCodeError{code: repoExitNotFound}
}

func (e environment) lookupValue(name string) string {
	if e.lookup == nil {
		return ""
	}
	v, _ := e.lookup(name)
	return v
}

func ruleFail(cmd *cobra.Command, step, format string, args ...any) error {
	printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, fmt.Sprintf(format, args...))
	return &exitCodeError{code: repoExitExists}
}

func (e workCtx) projectOnHost(cmd *cobra.Command, step, project string) error {
	host, err := projectHost(cmd, e.client, e.lookup)
	if err != nil {
		return err
	}
	projects, err := e.client.ListProjects(cmd.Context(), host)
	if err != nil {
		return repoFail(cmd, "work "+step, err)
	}
	for _, p := range projects {
		if p.Name == project {
			return nil
		}
	}
	printf(cmd.ErrOrStderr(), "utena: work %s: project %s is not known on host %s\n", step, project, host)
	return &exitCodeError{code: repoExitNotFound}
}

func (e workCtx) bd(cmd *cobra.Command, step string) (*work.Client, error) {
	wc, err := e.source.client()
	if err != nil {
		if msg, ok := setupMessage(err); ok {
			printf(cmd.ErrOrStderr(), "utena: %s\n", msg)
		} else {
			printf(cmd.ErrOrStderr(), "utena: work %s: %v\n", step, err)
		}
		return nil, &exitCodeError{code: exitcode.Other}
	}
	return wc, nil
}

func workFail(cmd *cobra.Command, step string, err error) error {
	out := cmd.ErrOrStderr()
	var rule *work.RuleError
	var move *work.MoveError
	var exitErr *bd.ExitError
	code := exitcode.Other
	msg := err.Error()
	if text, ok := setupMessage(err); ok {
		printf(out, "utena: %s\n", text)
		return &exitCodeError{code: code}
	}
	switch {
	case errors.As(err, &rule):
		code = repoExitExists
		msg = rule.Msg
	case errors.Is(err, work.ErrInvalid), errors.Is(err, bd.ErrDenied):
		code = exitcode.Usage
	case errors.As(err, &move):
		if errors.As(move.Err, &exitErr) {
			code = repoExitExists
		}
	case errors.As(err, &exitErr):
		code = repoExitExists
		if work.IsNotFound(err) {
			code = repoExitNotFound
		}
		if exitErr.Stderr != "" {
			msg = exitErr.Stderr
		}
	}
	printf(out, "utena: work %s: %s\n", step, msg)
	return &exitCodeError{code: code}
}

func validateIDs(cmd *cobra.Command, step string, ids ...string) error {
	for _, id := range ids {
		if err := work.ValidateID(id); err != nil {
			return workUsage(cmd, step, "%v", err)
		}
	}
	return nil
}

func validateTags(cmd *cobra.Command, step string, tags []string) error {
	for _, t := range tags {
		if err := work.ValidateTag(t); err != nil {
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
	var project, parent string
	var after, tags []string
	cmd := &cobra.Command{
		Use:   "new TITLE (-p PROJECT | --parent ID [--after ID]... [--tag TAG]...)",
		Short: "Make a piece in a project, or a task under a piece",
		Args:  exactlyOne("TITLE"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "new"
			title := args[0]
			if err := work.ValidateText("TITLE", title); err != nil {
				return workUsage(cmd, step, "%v", err)
			}
			if err := validateTags(cmd, step, tags); err != nil {
				return err
			}
			if err := validateIDs(cmd, step, after...); err != nil {
				return err
			}
			if cmd.Flags().Changed("project") {
				if err := validateProject(cmd, step, project); err != nil {
					return err
				}
			}
			if parent == "" {
				if len(after) > 0 || len(tags) > 0 {
					return workUsage(cmd, step, "--after and --tag go with --parent")
				}
				if project == "" {
					return workUsage(cmd, step, "a piece needs -p PROJECT")
				}
			} else if err := validateIDs(cmd, step, parent); err != nil {
				return err
			}
			who, err := e.actor(cmd, step, c)
			if err != nil {
				return err
			}
			if parent == "" {
				if err := e.projectOnHost(cmd, step, project); err != nil {
					return err
				}
			}
			wc, err := e.bd(cmd, step)
			if err != nil {
				return err
			}
			var id string
			if parent == "" {
				id, err = wc.NewPiece(cmd.Context(), who, title, project)
			} else {
				id, err = wc.NewTask(cmd.Context(), who, title, parent, project, after, tags)
			}
			if err != nil {
				return workFail(cmd, step, err)
			}
			printf(cmd.OutOrStdout(), "%s\n", id)
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVarP(&project, "project", "p", "", "project of a new piece (or the parent's, as a check)")
	cmd.Flags().StringVar(&parent, "parent", "", "make a task under this piece or task")
	cmd.Flags().StringArrayVar(&after, "after", nil, "the task waits for this item (repeatable)")
	cmd.Flags().StringArrayVar(&tags, "tag", nil, "a tag for the task (repeatable)")
	return cmd
}

func holder(it work.Item) string {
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

func typeName(it work.Item) string {
	if it.Type == "epic" {
		return "piece"
	}
	return it.Type
}

func newWorkLs(e workCtx) *cobra.Command {
	var c caller
	var project string
	var tags []string
	var ready, blocked, mine bool
	cmd := &cobra.Command{
		Use:   "ls [ID] [-p PROJECT] [--tag TAG]... [--ready | --blocked | --mine]",
		Short: "List open work, or show one item with its tasks",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("at most one ID is allowed")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "ls"
			chosen := 0
			for _, b := range []bool{ready, blocked, mine} {
				if b {
					chosen++
				}
			}
			if chosen > 1 {
				return workUsage(cmd, step, "--ready, --blocked and --mine exclude each other")
			}
			if len(args) == 1 && (chosen > 0 || project != "" || len(tags) > 0) {
				return workUsage(cmd, step, "an ID takes no other flag")
			}
			if cmd.Flags().Changed("project") {
				if err := validateProject(cmd, step, project); err != nil {
					return err
				}
			}
			if err := validateTags(cmd, step, tags); err != nil {
				return err
			}
			if len(args) == 1 {
				if err := validateIDs(cmd, step, args[0]); err != nil {
					return err
				}
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			who := id.actor
			wc, err := e.bd(cmd, step)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				return showItem(cmd, wc, who, args[0])
			}
			kind := work.ListOpen
			switch {
			case ready:
				kind = work.ListReady
			case blocked:
				kind = work.ListBlocked
			case mine:
				kind = work.ListMine
			}
			var items []work.Item
			if id.isAgent() && kind != work.ListMine {
				pieces, err := e.client.ListPieces(cmd.Context(), id.ws)
				if err != nil {
					return repoFail(cmd, "work "+step, err)
				}
				if len(pieces) == 0 {
					printf(cmd.ErrOrStderr(), "utena: work ls: no pieces are given to workspace %s\n", id.ws)
					return nil
				}
				items, err = wc.ListScoped(cmd.Context(), who, work.ScopedOptions{Pieces: pieces, Project: project, Tags: tags, Kind: kind})
				if err != nil {
					return workFail(cmd, step, err)
				}
			} else {
				items, err = wc.List(cmd.Context(), who, work.ListOptions{Project: project, Tags: tags, Kind: kind})
				if err != nil {
					return workFail(cmd, step, err)
				}
			}
			for _, it := range items {
				printf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\t%s\t%s\n", it.ID, typeName(it), it.Status, holder(it), joinOrDash(it.Projects()), it.Title)
			}
			if len(items) >= work.ListLimit {
				printf(cmd.ErrOrStderr(), "utena: work ls: showing the first %d items\n", work.ListLimit)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVarP(&project, "project", "p", "", "only items of this project")
	cmd.Flags().StringArrayVar(&tags, "tag", nil, "only items with this tag (repeatable)")
	cmd.Flags().BoolVar(&ready, "ready", false, "only tasks that are ready")
	cmd.Flags().BoolVar(&blocked, "blocked", false, "only tasks that are blocked")
	cmd.Flags().BoolVar(&mine, "mine", false, "only items the caller holds")
	return cmd
}

func showItem(cmd *cobra.Command, wc *work.Client, who, id string) error {
	it, err := wc.Show(cmd.Context(), who, id)
	if err != nil {
		return workFail(cmd, "ls", err)
	}
	kids, err := wc.Children(cmd.Context(), who, id)
	if err != nil {
		return workFail(cmd, "ls", err)
	}
	out := cmd.OutOrStdout()
	printf(out, "%s\t%s\n", it.ID, it.Title)
	printf(out, "type: %s\n", typeName(it))
	printf(out, "project: %s\n", joinOrDash(it.Projects()))
	printf(out, "status: %s\n", it.Status)
	printf(out, "holder: %s\n", holder(it))
	printf(out, "tags: %s\n", joinOrDash(it.Tags()))
	if it.Parent != "" {
		printf(out, "parent: %s\n", it.Parent)
	}
	if after := it.After(); len(after) > 0 {
		printf(out, "after: %s\n", strings.Join(after, ","))
	}
	if it.Notes != "" {
		printf(out, "notes:\n")
		for _, line := range strings.Split(it.Notes, "\n") {
			printf(out, "  %s\n", line)
		}
	}
	if len(kids) > 0 {
		printf(out, "tasks:\n")
		for _, k := range kids {
			printf(out, "%s\t%s\t%s\t%s\n", k.ID, k.Status, holder(k), k.Title)
		}
	}
	return nil
}

func newWorkNote(e workCtx) *cobra.Command {
	var c caller
	cmd := &cobra.Command{
		Use:   "note ID TEXT",
		Short: "Add a note to an item",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("exactly two operands, ID and TEXT, are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.simple(cmd, "note", c, args[0], func(ctx context.Context, wc *work.Client, who string) error {
				return wc.Note(ctx, who, args[0], args[1])
			}, func() error {
				if err := work.ValidateText("TEXT", args[1]); err != nil {
					return workUsage(cmd, "note", "%v", err)
				}
				return nil
			})
		},
	}
	addCaller(cmd, &c)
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
			return e.simple(cmd, "tag", c, args[0], func(ctx context.Context, wc *work.Client, who string) error {
				return wc.Tag(ctx, who, args[0], args[1:], remove)
			}, func() error { return validateTags(cmd, "tag", args[1:]) })
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().BoolVar(&remove, "rm", false, "remove the tags instead of adding them")
	return cmd
}

func newWorkClose(e workCtx) *cobra.Command {
	var c caller
	var reason string
	cmd := &cobra.Command{
		Use:   "close ID [--reason TEXT]",
		Short: "Close an item",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.simple(cmd, "close", c, args[0], func(ctx context.Context, wc *work.Client, who string) error {
				if !cmd.Flags().Changed("reason") {
					return wc.Close(ctx, who, args[0], "")
				}
				return wc.Close(ctx, who, args[0], reason)
			}, func() error {
				if cmd.Flags().Changed("reason") {
					if err := work.ValidateText("REASON", reason); err != nil {
						return workUsage(cmd, "close", "%v", err)
					}
				}
				return nil
			})
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&reason, "reason", "", "why it is closed")
	return cmd
}

func (e workCtx) simple(cmd *cobra.Command, step string, c caller, id string, do func(context.Context, *work.Client, string) error, check func() error) error {
	if err := validateIDs(cmd, step, id); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	who, err := e.actor(cmd, step, c)
	if err != nil {
		return err
	}
	wc, err := e.bd(cmd, step)
	if err != nil {
		return err
	}
	if err := do(cmd.Context(), wc, who); err != nil {
		return workFail(cmd, step, err)
	}
	return nil
}

func newWorkMove(e workCtx) *cobra.Command {
	var c caller
	var project string
	cmd := &cobra.Command{
		Use:   "move ID -p PROJECT",
		Short: "Move a piece and all its tasks to another project",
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
			who, err := e.actor(cmd, step, c)
			if err != nil {
				return err
			}
			if err := e.projectOnHost(cmd, step, project); err != nil {
				return err
			}
			wc, err := e.bd(cmd, step)
			if err != nil {
				return err
			}
			host, err := projectHost(cmd, e.client, e.lookup)
			if err != nil {
				return err
			}
			var recordErr error
			err = wc.Move(cmd.Context(), who, args[0], project, func(ctx context.Context) error {
				recordErr = e.client.SetPieceProject(ctx, host, args[0], project)
				return recordErr
			})
			if recordErr != nil {
				return repoFail(cmd, "work "+step, recordErr)
			}
			if err != nil {
				return workFail(cmd, step, err)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVarP(&project, "project", "p", "", "the project to move the piece to")
	return cmd
}

func newWorkAssign(e workCtx) *cobra.Command {
	var ws string
	cmd := &cobra.Command{
		Use:   "assign ID -w WS [NAME]",
		Short: "Give a piece to a workspace, or a task to one of its agents",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 1 || len(args) > 2 {
				return errors.New("an ID and at most one agent NAME are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "assign"
			id := args[0]
			if err := validateIDs(cmd, step, id); err != nil {
				return err
			}
			if !callerPattern.MatchString(ws) {
				return workUsage(cmd, step, "-w %q must match %s", ws, callerPattern)
			}
			agent := ""
			if len(args) == 2 {
				agent = args[1]
				if !callerPattern.MatchString(agent) {
					return workUsage(cmd, step, "NAME %q must match %s", agent, callerPattern)
				}
			}
			if err := repoConfigured(cmd, e.client); err != nil {
				return err
			}
			own, err := e.lookup.ownHost()
			if err != nil {
				return err
			}
			if own == "" {
				return workUsage(cmd, step, "no host: run utena config set host NAME")
			}
			row, err := e.client.GetWorkspace(cmd.Context(), ws)
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			if row.Host != own {
				return ruleFail(cmd, step, "workspace %s is on host %s, not this host", ws, row.Host)
			}
			if agent != "" {
				return e.assignTask(cmd, id, ws, agent)
			}
			wc, err := e.bd(cmd, step)
			if err != nil {
				return err
			}
			it, err := wc.Show(cmd.Context(), "owner", id)
			if err != nil {
				return workFail(cmd, step, err)
			}
			projects := it.Projects()
			switch {
			case it.Type != "epic":
				return ruleFail(cmd, step, "%s is a %s, not a piece; give NAME to give a task to an agent", id, it.Type)
			case it.Parent != "":
				return ruleFail(cmd, step, "%s is inside %s; give the piece", id, it.Parent)
			case it.Status == "closed":
				return ruleFail(cmd, step, "%s is closed", id)
			case len(projects) == 0:
				return ruleFail(cmd, step, "%s has no project label", id)
			case len(projects) > 1:
				return ruleFail(cmd, step, "%s has more than one project label", id)
			}
			if err := e.client.AssignPiece(cmd.Context(), ws, id, projects[0]); err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "the workspace to give the work to (required)")
	return cmd
}

func (e workCtx) assignTask(cmd *cobra.Command, id, ws, agent string) error {
	const step = "assign"
	agents, err := e.client.ListAgents(cmd.Context(), ws)
	if err != nil {
		return repoFail(cmd, "work "+step, err)
	}
	found := false
	for _, a := range agents {
		found = found || a.Name == agent
	}
	if !found {
		printf(cmd.ErrOrStderr(), "utena: work %s: agent %s is not in workspace %s on the utena server\n", step, agent, ws)
		return &exitCodeError{code: repoExitNotFound}
	}
	pieces, err := e.client.ListPieces(cmd.Context(), ws)
	if err != nil {
		return repoFail(cmd, "work "+step, err)
	}
	if !work.InScope(id, pieces) {
		return ruleFail(cmd, step, "%s is not in a piece given to %s; give the piece first", id, ws)
	}
	wc, err := e.bd(cmd, step)
	if err != nil {
		return err
	}
	it, err := wc.Show(cmd.Context(), "owner", id)
	if err != nil {
		return workFail(cmd, step, err)
	}
	if reason := it.NotReady(); reason != "" {
		return ruleFail(cmd, step, "%s is not ready: %s", id, reason)
	}
	if err := wc.Claim(cmd.Context(), ws+"."+agent, id); err != nil {
		return workFail(cmd, step, err)
	}
	return nil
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
			if len(args) == 0 {
				if !id.isAgent() {
					return workUsage(cmd, step, "without an ID the caller must be an agent: give -w WS --as NAME")
				}
				if len(id.tags) == 0 {
					return workUsage(cmd, step, "this agent has no tags; give it --tag at agent run, or pass an ID")
				}
			}
			wc, err := e.bd(cmd, step)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				return e.takeID(cmd, wc, id, args[0])
			}
			pieces, err := e.client.ListPieces(cmd.Context(), id.ws)
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			for _, p := range pieces {
				items, err := wc.ClaimReady(cmd.Context(), id.actor, p.ID, id.tags)
				if err != nil {
					return workFail(cmd, step, err)
				}
				if len(items) > 0 {
					for _, it := range items {
						printf(cmd.OutOrStdout(), "%s\t%s\n", it.ID, it.Title)
					}
					return nil
				}
			}
			printf(cmd.ErrOrStderr(), "utena: work take: nothing ready\n")
			return nil
		},
	}
	addCaller(cmd, &c)
	return cmd
}

func (e workCtx) takeID(cmd *cobra.Command, wc *work.Client, id identity, item string) error {
	const step = "take"
	if id.isAgent() {
		pieces, err := e.client.ListPieces(cmd.Context(), id.ws)
		if err != nil {
			return repoFail(cmd, "work "+step, err)
		}
		if !work.InScope(item, pieces) {
			return ruleFail(cmd, step, "%s is not in a piece given to workspace %s", item, id.ws)
		}
	}
	it, err := wc.Show(cmd.Context(), id.actor, item)
	if err != nil {
		return workFail(cmd, step, err)
	}
	heldByCaller := it.Type == "task" && it.Assignee == id.actor
	if reason := it.NotReady(); reason != "" && !heldByCaller {
		return ruleFail(cmd, step, "%s is not ready: %s", item, reason)
	}
	if err := wc.Claim(cmd.Context(), id.actor, item); err != nil {
		return workFail(cmd, step, err)
	}
	printf(cmd.OutOrStdout(), "%s\t%s\n", it.ID, it.Title)
	return nil
}

func newWorkRelease(e workCtx) *cobra.Command {
	var c caller
	cmd := &cobra.Command{
		Use:   "release ID",
		Short: "Give a task back, or take a piece back from its workspace",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "release"
			item := args[0]
			if err := validateIDs(cmd, step, item); err != nil {
				return err
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			wc, err := e.bd(cmd, step)
			if err != nil {
				return err
			}
			it, err := wc.Show(cmd.Context(), id.actor, item)
			if err != nil {
				return workFail(cmd, step, err)
			}
			switch it.Type {
			case "task":
				if err := wc.Unclaim(cmd.Context(), id.actor, item); err != nil {
					return workFail(cmd, step, err)
				}
				return nil
			case "epic":
				return e.releasePiece(cmd, wc, id.actor, item)
			}
			return ruleFail(cmd, step, "%s is a %s; only tasks and pieces can be released", item, it.Type)
		},
	}
	addCaller(cmd, &c)
	return cmd
}

func (e workCtx) releasePiece(cmd *cobra.Command, wc *work.Client, who, piece string) error {
	const step = "release"
	host, err := projectHost(cmd, e.client, e.lookup)
	if err != nil {
		return err
	}
	owner, err := e.client.PieceHolder(cmd.Context(), host, piece)
	if err != nil {
		if notFound(err) {
			return ruleFail(cmd, step, "%s is not given to a workspace", piece)
		}
		return repoFail(cmd, "work "+step, err)
	}
	held, err := wc.InProgress(cmd.Context(), who, owner.Project)
	if err != nil {
		return workFail(cmd, step, err)
	}
	for _, it := range held {
		if strings.HasPrefix(it.ID, piece+".") {
			return ruleFail(cmd, step, "task %s is held by %s; release it first", it.ID, holder(it))
		}
	}
	if err := e.client.ReleasePiece(cmd.Context(), owner.Workspace, piece); err != nil {
		return repoFail(cmd, "work "+step, err)
	}
	return nil
}
