package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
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
	group.AddCommand(newAgentNew(service, lookup, claims), renamedCommand(func() *cobra.Command { return newAgentNew(service, lookup, claims) }, "run", "agent run", "agent new"), newAgentSend(service, lookup, claims), newAgentWait(service, lookup, claims), newAgentLs(service, lookup, claims), newAgentStop(service, lookup), newAgentLog(service, lookup), newAgentAnswer(service, lookup), newAgentRm(service, lookup, claims), newAgentPark(service, client, lookup), newAgentResume(service, lookup))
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

// workspaceOperands checks the operands of a command that takes WS first and extra more
// after it. With the old -w WS spelling WS is not an operand.
func workspaceOperands(extra int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		want := extra + 1
		if cmd.Flags().Changed("w") {
			want--
		}
		if extra == 0 && len(args) == 0 && want == 1 {
			return fmt.Errorf("WS is required, such as: utena %s WS", cmd.CommandPath()[len("utena "):])
		}
		if len(args) != want {
			return fmt.Errorf("expected %d operand(s), got %d", want, len(args))
		}
		return nil
	}
}

func newWorkspaceNew(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var host, oldServer string
	var branch, base string
	cmd := &cobra.Command{
		Use:   "new NAME [REPO] [--host HOST] [--base B] [--branch B]",
		Short: "Create a workspace on a host, and check REPO out into it when REPO is given",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 1 || len(args) > 2 {
				return errors.New("NAME and at most one REPO are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name, repo := args[0], ""
			if len(args) == 2 {
				repo = args[1]
			}
			if repo == "" && (cmd.Flags().Changed("base") || cmd.Flags().Changed("branch")) {
				return usageFail(cmd, "new", "--base and --branch go with REPO")
			}
			hostName, server, err := lookup.hostFlag(cmd, &host, &oldServer)
			if err != nil {
				return err
			}
			if hostName == "" {
				own, err := lookup.ownHost()
				if err != nil {
					return err
				}
				if own == "" {
					return exitWith(lookup.stderr, exitcode.Usage, "no host for the workspace: pass --host HOST or run utena config set host NAME")
				}
				hostName = own
			}
			path, err := service.New(cmd.Context(), server, hostName, name)
			if err != nil {
				return report(cmd, err)
			}
			printf(cmd.OutOrStdout(), "%s\n", path)
			if repo == "" {
				return nil
			}
			opts := workspace.CheckoutOptions{Workspace: name, Repo: repo}
			if cmd.Flags().Changed("branch") {
				opts.Branch = &branch
			}
			if cmd.Flags().Changed("base") {
				opts.Base = &base
			}
			checkedOut, err := service.Checkout(cmd.Context(), server, opts)
			if err != nil {
				code := report(cmd, err)
				printf(cmd.ErrOrStderr(), "utena: workspace %s was created; run utena workspace checkout %s %s to try the checkout again\n", name, name, repo)
				return code
			}
			printf(cmd.OutOrStdout(), "%s\n", checkedOut)
			return nil
		},
	}
	cmd.Flags().StringVar(&host, "host", "", "host to create the workspace on (default: this machine's host)")
	cmd.Flags().StringVarP(&oldServer, "S", "S", "", "renamed --host")
	_ = cmd.Flags().MarkHidden("S")
	cmd.Flags().StringVar(&branch, "branch", "", "new branch of the checkout, default the workspace name")
	cmd.Flags().StringVar(&base, "base", "", "base branch of the checkout, default the repo's default branch")
	return cmd
}

func newWorkspaceCheckout(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var (
		lt           legacyTarget
		branch, base string
	)
	cmd := &cobra.Command{
		Use:   "checkout WS REPO",
		Short: "Check a repo out into a workspace",
		Args:  workspaceOperands(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, rest, err := splitWorkspace(cmd, "checkout", &lt, args)
			if err != nil {
				return err
			}
			server, err := lookup.serverOf(cmd, ws, &lt)
			if err != nil {
				return err
			}
			opts := workspace.CheckoutOptions{Workspace: ws, Repo: rest[0]}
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
	addLegacyTarget(cmd, &lt)
	cmd.Flags().StringVar(&branch, "branch", "", "new branch, default the workspace name")
	cmd.Flags().StringVar(&base, "base", "", "base branch, default the repo's default branch")
	return cmd
}

func newWorkspaceStart(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var lt legacyTarget
	cmd := &cobra.Command{
		Use:   "start WS",
		Short: "Open a workspace's session",
		Args:  exactlyOne("WS"),
		RunE: func(cmd *cobra.Command, args []string) error {
			server, err := lookup.serverOf(cmd, args[0], &lt)
			if err != nil {
				return err
			}
			name, err := service.Start(cmd.Context(), rex.Target{Server: server}, args[0])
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
	addLegacyServer(cmd, &lt)
	return cmd
}

func newWorkspaceStop(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var lt legacyTarget
	cmd := &cobra.Command{
		Use:   "stop WS",
		Short: "Stop a workspace's session and its agents, keeping everything else",
		Args:  exactlyOne("WS"),
		RunE: func(cmd *cobra.Command, args []string) error {
			server, err := lookup.serverOf(cmd, args[0], &lt)
			if err != nil {
				return err
			}
			name, err := service.Stop(cmd.Context(), server, args[0])
			return finish(cmd, name, err)
		},
	}
	addLegacyServer(cmd, &lt)
	return markDestructive(cmd)
}

func newWorkspaceRm(service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	var lt legacyTarget
	var force bool
	cmd := &cobra.Command{
		Use:   "rm WS [--force]",
		Short: "Stop a workspace and delete it, its worktrees and their branches; refuses on uncommitted changes, commits not on any remote or unknown clones unless --force",
		Args:  exactlyOne("WS"),
		RunE: func(cmd *cobra.Command, args []string) error {
			server, err := lookup.serverOf(cmd, args[0], &lt)
			if err != nil {
				return err
			}
			here := lookup.ownEndpoint(cmd.Context())
			name, findings, err := service.Remove(cmd.Context(), server, here, args[0], force, claims)
			if err == nil && findings != "" {
				printf(cmd.ErrOrStderr(), "utena: --force deleted %s; it had:\n%s", name, strings.TrimRight(findings, "\n")+"\n")
			}
			return finish(cmd, name, err)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "delete the workspace even with uncommitted changes, commits not on any remote, stashes or unknown clones (that work is lost)")
	addLegacyServer(cmd, &lt)
	return markDestructive(cmd)
}

type workspaceRow struct {
	Name  string `json:"name"`
	Host  string `json:"host"`
	State string `json:"state"`
}

func newWorkspaceLs(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var host, oldServer string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls [--host HOST]",
		Short: "List the utena server's workspaces, their host and whether they are running",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			hostName, _, err := lookup.hostFlag(cmd, &host, &oldServer)
			if err != nil {
				return err
			}
			entries, err := service.List(cmd.Context(), hostName)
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
	cmd.Flags().StringVar(&host, "host", "", "only the workspaces on this host (a host name on the utena server)")
	cmd.Flags().StringVarP(&oldServer, "S", "S", "", "renamed --host")
	_ = cmd.Flags().MarkHidden("S")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newWorkspaceCp(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var opts workspace.CopyOptions
	var ignoredSrc, ignoredDst string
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
			for _, flag := range []string{"src-server", "dst-server"} {
				if cmd.Flags().Changed(flag) {
					printf(cmd.ErrOrStderr(), "utena: --%s is no longer needed and is ignored: the utena server knows each workspace's host\n", flag)
				}
			}
			var none legacyTarget
			var err error
			// A malformed operand is left for the service to refuse (exit 2) before any call.
			if ws, _, _ := strings.Cut(args[0], ":"); wsNamePattern.MatchString(ws) {
				if opts.SrcServer, err = lookup.serverOf(cmd, ws, &none); err != nil {
					return err
				}
			}
			if ws, _, _ := strings.Cut(args[1], ":"); wsNamePattern.MatchString(ws) {
				if opts.DstServer, err = lookup.serverOf(cmd, ws, &none); err != nil {
					return err
				}
			}
			opts.Src, opts.Dst = args[0], args[1]
			if err := service.Copy(cmd.Context(), opts); err != nil {
				return report(cmd, err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&ignoredSrc, "src-server", "", "no longer needed")
	cmd.Flags().StringVar(&ignoredDst, "dst-server", "", "no longer needed")
	_ = cmd.Flags().MarkHidden("src-server")
	_ = cmd.Flags().MarkHidden("dst-server")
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
