package main

import (
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func newWorkspace(stderr io.Writer, service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	group := &cobra.Command{Use: "workspace", Short: "Create, start, list and remove workspaces"}
	groupOnly(group, stderr)
	group.AddCommand(newWorkspaceNew(service, lookup), newWorkspaceCheckout(service, lookup), newWorkspaceStart(service, lookup), newWorkspaceStop(service, lookup), newWorkspaceRm(service, lookup, claims), newWorkspaceLs(service, lookup), newWorkspaceCp(service, lookup))
	return group
}

func newAgent(stderr io.Writer, service *workspace.Service, client *api.Client, lookup hostLookup, claims *claimHook) *cobra.Command {
	group := &cobra.Command{Use: "agent", Short: "Start coding agents in a workspace"}
	groupOnly(group, stderr)
	group.AddCommand(newAgentNew(service, lookup), renamedCommand(func() *cobra.Command { return newAgentNew(service, lookup) }, "run", "agent run", "agent new"), newAgentSend(service, lookup, claims), newAgentWait(service, lookup, claims), newAgentLs(service, lookup, claims), newAgentStop(service, lookup), newAgentRm(service, lookup, claims), newAgentPark(service, client, lookup), newAgentResume(service, lookup))
	return group
}

func exactlyTwo(first, second string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != 2 {
			return errors.New("exactly two operands, " + first + " and " + second + ", are required")
		}
		return nil
	}
}

func exactlyOne(what string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("exactly one " + what + " is required")
		}
		return nil
	}
}

func newWorkspaceNew(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var server string
	cmd := &cobra.Command{
		Use:   "new NAME",
		Short: "Create a workspace on a host",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			host, err := lookup.rowHost(cmd.Context(), cmd, "S", &server)
			if err != nil {
				return err
			}
			path, err := service.New(cmd.Context(), server, host, args[0])
			return finish(cmd, path, err)
		},
	}
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	return cmd
}

func newWorkspaceCheckout(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var (
		server       string
		ws           string
		branch, base string
	)
	cmd := &cobra.Command{
		Use:   "checkout REPO",
		Short: "Check a repo out into a workspace",
		Args:  exactlyOne("REPO"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			opts := workspace.CheckoutOptions{Workspace: ws, Repo: args[0]}
			if cmd.Flags().Changed("branch") {
				opts.Branch = &branch
			}
			if cmd.Flags().Changed("base") {
				opts.Base = &base
			}
			path, err := service.Checkout(cmd.Context(), server, opts)
			return finish(cmd, path, err)
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	cmd.Flags().StringVar(&branch, "branch", "", "new branch, default the workspace name")
	cmd.Flags().StringVar(&base, "base", "", "base branch, default the repo's default branch")
	return cmd
}

func newWorkspaceStart(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var target rex.Target
	cmd := &cobra.Command{
		Use:   "start WS",
		Short: "Open a workspace's session",
		Args:  exactlyOne("WS"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &target.Server); err != nil {
				return err
			}
			name, err := service.Start(cmd.Context(), target, args[0])
			var resume *workspace.ResumeError
			if errors.As(err, &resume) {
				for _, failure := range resume.Failures {
					printf(cmd.ErrOrStderr(), "utena: resume %s: %v\n", failure.Name, failure.Err)
				}
				return &exitCodeError{code: workspace.ExitRex}
			}
			return finish(cmd, name, err)
		},
	}
	cmd.Flags().StringVarP(&target.Server, "S", "S", "", "rex server")
	return cmd
}

func newWorkspaceStop(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var server string
	cmd := &cobra.Command{
		Use:   "stop [-S HOST] WS",
		Short: "Stop a workspace's session and its agents, keeping everything else",
		Args:  exactlyOne("WS"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			name, err := service.Stop(cmd.Context(), server, args[0])
			return finish(cmd, name, err)
		},
	}
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	return markDestructive(cmd)
}

func newWorkspaceRm(service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	var server string
	cmd := &cobra.Command{
		Use:   "rm WS",
		Short: "Stop a workspace and delete it, its worktrees and their branches",
		Args:  exactlyOne("WS"),
		RunE: func(cmd *cobra.Command, args []string) error {
			here, err := lookup.hereEndpoint(cmd.Context(), cmd, "S", &server)
			if err != nil {
				return err
			}
			name, err := service.Remove(cmd.Context(), server, here, args[0], claims)
			return finish(cmd, name, err)
		},
	}
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	return markDestructive(cmd)
}

type workspaceRow struct {
	Name  string `json:"name"`
	Host  string `json:"host"`
	State string `json:"state"`
}

func newWorkspaceLs(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var server string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls [-S HOST]",
		Short: "List the utena server's workspaces, their host and whether they are running",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			host, err := lookup.resolveNamed(cmd.Context(), cmd, "S", &server)
			if err != nil {
				return err
			}
			entries, err := service.List(cmd.Context(), host)
			var failed *workspace.HostsError
			if err != nil && !errors.As(err, &failed) {
				return report(cmd, err)
			}
			rows := make([]workspaceRow, 0, len(entries))
			table := make([][]string, 0, len(entries))
			for _, e := range entries {
				rows = append(rows, workspaceRow{Name: e.Name, Host: e.Host, State: e.State})
				table = append(table, []string{e.Name, e.Host, e.State})
			}
			if asJSON {
				printJSON(cmd.OutOrStdout(), map[string]any{"workspaces": rows})
			} else {
				printTable(cmd.OutOrStdout(), []string{"NAME", "HOST", "STATE"}, table)
			}
			if failed != nil {
				for _, f := range failed.Failures {
					printf(cmd.ErrOrStderr(), "utena: host %s: %v\n", f.Host, f.Err)
				}
				return &exitCodeError{code: workspace.ExitRex}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&server, "S", "S", "", "host name on the utena server")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newWorkspaceCp(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var opts workspace.CopyOptions
	cmd := &cobra.Command{
		Use:   "cp SRC DST",
		Short: "Copy docs between workspaces, across hosts",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("exactly two operands, SRC and DST, are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "src-server", &opts.SrcServer); err != nil {
				return err
			}
			if err := lookup.resolve(cmd.Context(), cmd, "dst-server", &opts.DstServer); err != nil {
				return err
			}
			opts.Src, opts.Dst = args[0], args[1]
			if err := service.Copy(cmd.Context(), opts); err != nil {
				return report(cmd, err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.SrcServer, "src-server", "", "rex server of SRC's workspace")
	cmd.Flags().StringVar(&opts.DstServer, "dst-server", "", "rex server of DST's workspace")
	return cmd
}

func report(cmd *cobra.Command, err error) error {
	printf(cmd.ErrOrStderr(), "utena: %v\n", err)
	var wsErr *workspace.Error
	if errors.As(err, &wsErr) {
		return &exitCodeError{code: wsErr.Code}
	}
	return &exitCodeError{code: workspace.ExitRex}
}

func finish(cmd *cobra.Command, path string, err error) error {
	if err != nil {
		return report(cmd, err)
	}
	printf(cmd.OutOrStdout(), "%s\n", path)
	return nil
}
