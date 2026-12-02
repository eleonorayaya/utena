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
	group.AddCommand(newWorkNew(e), newWorkLs(e), newWorkNote(e), newWorkTag(e), newWorkClose(e), newWorkMove(e))
	return group
}

func workUsage(cmd *cobra.Command, step, format string, args ...any) error {
	printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, fmt.Sprintf(format, args...))
	return &exitCodeError{code: exitcode.Usage}
}

func (e workCtx) actor(cmd *cobra.Command, step string, c caller) (string, error) {
	hasW, hasAs := cmd.Flags().Changed("w"), cmd.Flags().Changed("as")
	if !hasW && !hasAs {
		return "owner", nil
	}
	if hasW != hasAs {
		return "", workUsage(cmd, step, "-w and --as go together: give both or neither")
	}
	if !callerPattern.MatchString(c.ws) {
		return "", workUsage(cmd, step, "-w %q must match %s", c.ws, callerPattern)
	}
	if !callerPattern.MatchString(c.agent) {
		return "", workUsage(cmd, step, "--as %q must match %s", c.agent, callerPattern)
	}
	if err := repoConfigured(cmd, e.client); err != nil {
		return "", err
	}
	missing := fmt.Sprintf("agent %s is not in workspace %s in the record", c.agent, c.ws)
	agents, err := e.client.ListAgents(cmd.Context(), c.ws)
	if err != nil {
		if notFound(err) {
			printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, missing)
			return "", &exitCodeError{code: repoExitNotFound}
		}
		return "", repoFail(cmd, "work "+step, err)
	}
	for _, a := range agents {
		if a.Name == c.agent {
			return c.ws + "." + c.agent, nil
		}
	}
	printf(cmd.ErrOrStderr(), "utena: work %s: %s\n", step, missing)
	return "", &exitCodeError{code: repoExitNotFound}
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
		printf(cmd.ErrOrStderr(), "utena: work %s: %v\n", step, err)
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
			who, err := e.actor(cmd, step, c)
			if err != nil {
				return err
			}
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
			items, err := wc.List(cmd.Context(), who, work.ListOptions{Project: project, Tags: tags, Kind: kind})
			if err != nil {
				return workFail(cmd, step, err)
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
			if err := wc.Move(cmd.Context(), who, args[0], project); err != nil {
				return workFail(cmd, step, err)
			}
			return nil
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVarP(&project, "project", "p", "", "the project to move the piece to")
	return cmd
}
