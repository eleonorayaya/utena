package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func positionalCount(cmd *cobra.Command, args []string) int {
	n := cmd.ArgsLenAtDash()
	if n >= 0 {
		return n
	}
	return len(args)
}

func newAgentRun(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var ws, server, kind, model string
	var tags []string
	c := &cobra.Command{
		Use:   "run -w WS [-S HOST] [--kind claude|opencode] [--model MODEL] [--tag TAG]... NAME [PROMPT] [-- ARG...]",
		Short: "Start a coding agent in a running workspace",
		Args: func(cmd *cobra.Command, args []string) error {
			if n := positionalCount(cmd, args); n < 1 || n > 2 {
				return errors.New("NAME and at most one PROMPT are required")
			}
			return nil
		},
	}
	c.RunE = func(c *cobra.Command, args []string) error {
		if c.Flags().Changed("model") && model == "" {
			return errors.New("--model must not be empty")
		}
		for _, tag := range tags {
			if err := api.ValidateTag(tag); err != nil {
				return err
			}
		}
		n := positionalCount(c, args)
		extra := args[n:]
		args = args[:n]
		if err := lookup.resolve(c.Context(), c, "S", &server); err != nil {
			return err
		}
		k, ok := workspace.KindNamed(kind)
		if !ok {
			return fmt.Errorf("--kind must be claude or opencode, got %q", kind)
		}
		prompt := ""
		if len(args) == 2 {
			prompt = args[1]
		}
		name, err := service.RunAgent(c.Context(), server, ws, args[0], prompt, k, workspace.LaunchOptions{Model: model, Args: extra}, tags)
		return finish(c, name, err)
	}
	c.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	c.Flags().StringVarP(&server, "S", "S", "", "rex server")
	c.Flags().StringVar(&kind, "kind", "claude", "agent kind: claude or opencode")
	c.Flags().StringVar(&model, "model", "", "model for the agent (claude: --model, opencode: -m)")
	c.Flags().StringArrayVar(&tags, "tag", nil, "a tag the agent takes work by (repeatable)")
	return c
}

type agentRow struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	State string   `json:"state"`
	Tasks []string `json:"tasks"`
}

func newAgentLs(service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	var ws, server string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls -w WS [-S HOST]",
		Short: "List a workspace's agents and what each is doing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			hostGiven := cmd.Flags().Changed("S")
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			entries, err := service.ListAgents(cmd.Context(), server, ws)
			if err != nil {
				return report(cmd, err)
			}
			held, mark, claimErr := map[string][]string{}, "-", error(nil)
			if len(entries) > 0 {
				names := make([]string, len(entries))
				for i, e := range entries {
					names[i] = e.Name
				}
				held, mark, claimErr = claims.AgentClaims(cmd.Context(), ws, names)
			}
			rows := make([]agentRow, 0, len(entries))
			table := make([][]string, 0, len(entries))
			for _, e := range entries {
				tasks := mark
				var ids []string
				if mark != "?" {
					ids = held[e.Name]
					if ids == nil {
						ids = []string{}
					}
				}
				if mark == "" {
					tasks = "-"
					if len(ids) > 0 {
						tasks = strings.Join(ids, ",")
					}
				}
				rows = append(rows, agentRow{Name: e.Name, Kind: e.Kind, State: e.State, Tasks: ids})
				table = append(table, []string{e.Name, e.Kind, e.State, tasks})
			}
			if asJSON {
				printJSON(cmd.OutOrStdout(), map[string]any{"agents": rows})
			} else {
				printTable(cmd.OutOrStdout(), []string{"NAME", "KIND", "STATE", "TASKS"}, table)
			}
			if claimErr != nil {
				printf(cmd.ErrOrStderr(), "utena: agent ls: the work database was not read: %v; TASKS shows ?\n", claimErr)
			}
			printRestartHint(cmd, hostGiven, ws, entries)
			return nil
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func printRestartHint(cmd *cobra.Command, hostGiven bool, ws string, entries []workspace.AgentEntry) {
	var names []string
	for _, e := range entries {
		if e.Kind == "claude" && e.State == "unknown" {
			names = append(names, e.Name)
		}
	}
	if len(names) == 0 {
		return
	}
	host := ""
	if hostGiven {
		host = "HOST"
	}
	if len(names) == 1 {
		printf(cmd.ErrOrStderr(), "utena: agent ls: %s reports no status; if Rex restarted, run: %s\n", names[0], workspace.RecoveryCommand(host, ws, names[0]))
		return
	}
	printf(cmd.ErrOrStderr(), "utena: agent ls: %s report no status; if Rex restarted, run: %s\n", strings.Join(names, ", "), workspace.RecoveryLoop(host, ws, names))
}

func newAgentNamed(use, short string, act func(*workspace.Service, context.Context, string, string, string) (string, error), service *workspace.Service, lookup hostLookup) *cobra.Command {
	var ws, server string
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			name, err := act(service, cmd.Context(), server, ws, args[0])
			return finish(cmd, name, err)
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	return cmd
}

func newAgentStop(service *workspace.Service, lookup hostLookup) *cobra.Command {
	return newAgentNamed("stop -w WS [-S HOST] NAME", "Stop an agent and keep its row on the utena server", (*workspace.Service).StopAgent, service, lookup)
}

func newAgentResume(service *workspace.Service, lookup hostLookup) *cobra.Command {
	return newAgentNamed("resume -w WS [-S HOST] NAME", "Start a stopped agent again with its conversation", (*workspace.Service).ResumeAgent, service, lookup)
}

func newAgentRm(service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	remove := func(s *workspace.Service, ctx context.Context, server, ws, name string) (string, error) {
		return s.RemoveAgent(ctx, server, ws, name, claims)
	}
	return newAgentNamed("rm -w WS [-S HOST] NAME", "Stop an agent, free the tasks it holds and forget it", remove, service, lookup)
}
