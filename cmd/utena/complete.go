package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

type completion struct {
	command string
	args    []cobra.CompletionFunc
	flags   map[string]cobra.CompletionFunc
}

type completer struct {
	workspace *workspace.Service
	rex       *rex.Client
	env       environment
	lookup    hostLookup
}

func newCompleter(svc services, env environment) *completer {
	return &completer{workspace: svc.workspace, rex: svc.rex, env: env, lookup: hostLookup{env: env}}
}

func completions(c *completer) []completion {
	rows := c.coreRows()
	return rows
}

func (c *completer) coreRows() []completion {
	host := map[string]cobra.CompletionFunc{"S": c.Hosts()}
	paneFlagRows := map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S")}
	openIDs := c.WorkIDs(api.WorkQuery{}, nil, false, false)
	openOrGateIDs := c.WorkIDs(api.WorkQuery{}, nil, true, false)
	one := func(fn cobra.CompletionFunc) []cobra.CompletionFunc { return []cobra.CompletionFunc{fn} }
	return []completion{
		{command: "workspace new", flags: host},
		{command: "workspace checkout", flags: map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S")}},
		{command: "workspace start", args: []cobra.CompletionFunc{c.Workspaces("S")}, flags: host},
		{command: "workspace stop", args: []cobra.CompletionFunc{c.Workspaces("S")}, flags: host},
		{command: "workspace rm", args: []cobra.CompletionFunc{c.Workspaces("S")}, flags: host},
		{command: "workspace ls", flags: host},
		{
			command: "workspace cp",
			args:    []cobra.CompletionFunc{operand(c.Workspaces("src-server")), operand(c.Workspaces("dst-server"))},
			flags:   map[string]cobra.CompletionFunc{"src-server": c.Hosts(), "dst-server": c.Hosts()},
		},
		{command: "host rm", args: []cobra.CompletionFunc{c.Hosts()}},
		{command: "project new", flags: map[string]cobra.CompletionFunc{"repo": c.Repos()}},
		{command: "project rm", args: []cobra.CompletionFunc{c.Projects()}},
		{command: "work new", flags: map[string]cobra.CompletionFunc{"project": c.Projects(), "parent": openIDs, "after": openIDs}},
		{command: "work ls", flags: map[string]cobra.CompletionFunc{"project": c.Projects()}},
		{command: "work show", args: one(openOrGateIDs)},
		{command: "work note", args: one(openOrGateIDs)},
		{command: "work wait", args: one(c.WorkIDs(api.WorkQuery{}, []string{"task"}, false, false))},
		{command: "work tag", args: one(openIDs)},
		{command: "work edit", args: one(openIDs), flags: map[string]cobra.CompletionFunc{"after": openIDs, "no-after": openIDs}},
		{command: "work close", args: one(openOrGateIDs)},
		{command: "work move", args: one(c.WorkIDs(api.WorkQuery{}, []string{"piece"}, false, false)), flags: map[string]cobra.CompletionFunc{"project": c.Projects()}},
		{command: "work assign", args: one(openIDs)},
		{command: "work take", args: one(c.WorkIDs(api.WorkQuery{Ready: true}, nil, false, true))},
		{command: "work release", args: one(openIDs)},
		{command: "pane run", flags: paneFlagRows},
		{command: "pane send", flags: paneFlagRows},
		{command: "pane capture", flags: paneFlagRows},
		{command: "pane ls", flags: paneFlagRows},
		{command: "pane rm", flags: paneFlagRows},
		{command: "agent ls", flags: map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S")}},
		{command: "agent stop", flags: map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S")}},
		{command: "agent rm", flags: map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S")}},
		{command: "agent run", flags: map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S"), "kind": kindNames()}},
		{command: "agent send", flags: map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S")}},
		{command: "agent wait", flags: map[string]cobra.CompletionFunc{"S": c.Hosts(), "w": c.Workspaces("S")}},
	}
}

func registerCompletions(root *cobra.Command, table []completion) {
	for _, row := range table {
		cmd := root
		for _, name := range strings.Fields(row.command) {
			var next *cobra.Command
			for _, sub := range cmd.Commands() {
				if sub.Name() == name {
					next = sub
				}
			}
			if next == nil {
				panic(fmt.Sprintf("completion row for unknown command %q", row.command))
			}
			cmd = next
		}
		args := row.args
		cmd.ValidArgsFunction = func(cmd *cobra.Command, got []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if len(got) >= len(args) {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return args[len(got)](cmd, got, toComplete)
		}
		for flag, fn := range row.flags {
			if err := cmd.RegisterFlagCompletionFunc(flag, fn); err != nil {
				panic(fmt.Sprintf("completion row for %q: %v", row.command, err))
			}
		}
	}
	sweep(root)
}

func sweep(cmd *cobra.Command) {
	if cmd.Runnable() && cmd.ValidArgsFunction == nil && len(cmd.ValidArgs) == 0 {
		cmd.ValidArgsFunction = cobra.NoFileCompletions
	}
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if f.Value.Type() == "bool" {
			return
		}
		if _, ok := cmd.GetFlagCompletionFunc(f.Name); !ok {
			_ = cmd.RegisterFlagCompletionFunc(f.Name, cobra.NoFileCompletions)
		}
	})
	for _, sub := range cmd.Commands() {
		sweep(sub)
	}
}

type source func(ctx context.Context, cmd *cobra.Command, toComplete string) ([]string, error)

func (c *completer) wrap(list source) cobra.CompletionFunc {
	return func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		cfg, _, err := loadClientConfig(c.env)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		ctx, cancel := context.WithTimeout(ctx, cfg.ProbeTimeoutValue())
		defer cancel()
		candidates, err := list(ctx, cmd, toComplete)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var out []string
		for _, candidate := range candidates {
			if strings.HasPrefix(candidate, toComplete) {
				out = append(out, candidate)
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func (c *completer) Hosts() cobra.CompletionFunc {
	return c.wrap(func(ctx context.Context, _ *cobra.Command, _ string) ([]string, error) {
		conn, err := loadUtena(c.env)
		if err != nil {
			return nil, err
		}
		hosts, err := conn.api.ListHosts(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(hosts))
		for _, h := range hosts {
			out = append(out, h.Name+"\t"+h.Endpoint)
		}
		return out, nil
	})
}

func (c *completer) Repos() cobra.CompletionFunc {
	return c.wrap(func(ctx context.Context, _ *cobra.Command, _ string) ([]string, error) {
		conn, err := loadUtena(c.env)
		if err != nil {
			return nil, err
		}
		repos, err := conn.api.ListRepos(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(repos))
		for _, r := range repos {
			out = append(out, r.Name+"\t"+r.URL)
		}
		return out, nil
	})
}

func (c *completer) Projects() cobra.CompletionFunc {
	return c.wrap(func(ctx context.Context, _ *cobra.Command, _ string) ([]string, error) {
		conn, err := loadUtena(c.env)
		if err != nil {
			return nil, err
		}
		if conn.cfg.Host == "" {
			return nil, errors.New("client.host is not set")
		}
		projects, err := conn.api.ListProjects(ctx, conn.cfg.Host)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(projects))
		for _, p := range projects {
			out = append(out, p.Name)
		}
		return out, nil
	})
}

func (c *completer) WorkIDs(q api.WorkQuery, types []string, gates, asCaller bool) cobra.CompletionFunc {
	return c.wrap(func(ctx context.Context, cmd *cobra.Command, _ string) ([]string, error) {
		conn, err := loadUtena(c.env)
		if err != nil {
			return nil, err
		}
		client := conn.api
		if asCaller {
			who, err := resolveCaller(cmd, c.env, flagCaller(cmd))
			if err != nil {
				return nil, err
			}
			if who.ws != "" {
				client = client.As(who.ws, who.agent)
			}
		}
		list, err := client.ListWork(ctx, q)
		if err != nil {
			return nil, err
		}
		found := list.Items
		if gates {
			listed := make(map[string]bool, len(found))
			for _, it := range found {
				listed[it.ID] = true
			}
			found = slices.Clone(found)
			for _, it := range list.WaitingOn {
				if !listed[it.ID] {
					listed[it.ID] = true
					found = append(found, it)
				}
			}
		}
		out := make([]string, 0, len(found))
		for _, it := range found {
			if len(types) > 0 && !slices.Contains(types, it.Type) {
				continue
			}
			out = append(out, it.ID+"\t"+strings.ReplaceAll(it.Title, "\t", " "))
		}
		return out, nil
	})
}

func flagCaller(cmd *cobra.Command) caller {
	ws, _ := cmd.Flags().GetString("w")
	agent, _ := cmd.Flags().GetString("as")
	return caller{ws: ws, agent: agent}
}

func (c *completer) target(ctx context.Context, cmd *cobra.Command, hostFlag string) (rex.Target, error) {
	if !cmd.Flags().Changed(hostFlag) {
		return rex.Target{}, nil
	}
	name, err := cmd.Flags().GetString(hostFlag)
	if err != nil {
		return rex.Target{}, err
	}
	endpoint, err := c.lookup.endpoint(ctx, name)
	if err != nil {
		return rex.Target{}, err
	}
	return rex.Target{Server: endpoint}, nil
}

func (c *completer) Workspaces(hostFlag string) cobra.CompletionFunc {
	return c.wrap(func(ctx context.Context, cmd *cobra.Command, _ string) ([]string, error) {
		host := ""
		if cmd.Flags().Changed(hostFlag) {
			name, err := cmd.Flags().GetString(hostFlag)
			if err != nil {
				return nil, err
			}
			if _, err := c.lookup.endpoint(ctx, name); err != nil {
				return nil, err
			}
			host = name
		}
		entries, err := c.workspace.List(ctx, host)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(entries))
		for _, e := range entries {
			out = append(out, e.Name+"\t"+e.State)
		}
		return out, nil
	})
}

func (c *completer) Sessions(hostFlag string) cobra.CompletionFunc {
	return c.wrap(func(ctx context.Context, cmd *cobra.Command, _ string) ([]string, error) {
		target, err := c.target(ctx, cmd, hostFlag)
		if err != nil {
			return nil, err
		}
		sessions, err := c.rex.ListSessions(ctx, target)
		if err != nil {
			return nil, err
		}
		seen := make(map[string]bool, len(sessions))
		var out []string
		for _, s := range sessions {
			if s.Label == "" || seen[s.Label] {
				continue
			}
			seen[s.Label] = true
			out = append(out, s.Label+"\t"+s.SessionID)
		}
		return out, nil
	})
}

func kindNames() cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		var out []string
		for _, kind := range []string{"claude", "opencode"} {
			if strings.HasPrefix(kind, toComplete) {
				out = append(out, kind)
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func operand(inner cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if strings.Contains(toComplete, ":") {
			return nil, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
		}
		out, directive := inner(cmd, args, toComplete)
		return out, directive | cobra.ShellCompDirectiveNoSpace
	}
}
