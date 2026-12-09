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

func newAgentNew(service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	var lt legacyTarget
	var kind, model, task string
	var tags []string
	c := &cobra.Command{
		Use:   "new [--kind claude|opencode] [--model MODEL] [--tag TAG]... [--task ID] WS.NAME [PROMPT] [-- ARG...]",
		Short: "Start a coding agent in a running workspace",
		Args: func(cmd *cobra.Command, args []string) error {
			if n := positionalCount(cmd, args); n < 1 || n > 2 {
				return errors.New("WS.NAME and at most one PROMPT are required")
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
		if c.Flags().Changed("task") {
			if err := api.ValidateItemID(task); err != nil {
				return fmt.Errorf("--task: %w", err)
			}
		}
		n := positionalCount(c, args)
		extra := args[n:]
		args = args[:n]
		ws, name, rest, err := splitAgent(c, "new", &lt, args)
		if err != nil {
			return err
		}
		server, err := lookup.serverOf(c, ws, &lt)
		if err != nil {
			return err
		}
		k, ok := workspace.KindNamed(kind)
		if !ok {
			return fmt.Errorf("--kind must be claude or opencode, got %q", kind)
		}
		prompt := ""
		if len(rest) == 1 {
			prompt = rest[0]
		}
		name, err = service.RunAgent(c.Context(), server, ws, name, prompt, task, k, workspace.LaunchOptions{Model: model, Args: extra}, tags, claims)
		var refused *workspace.AssignRefused
		if errors.As(err, &refused) {
			// The agent is running: say so, then fail the way work assign does.
			printf(c.OutOrStdout(), "%s\n", name)
			return repoFail(c, "work assign", refused.Err)
		}
		return finish(c, name, err)
	}
	addLegacyTarget(c, &lt)
	c.Flags().StringVar(&kind, "kind", "claude", "agent kind: claude or opencode")
	c.Flags().StringVar(&model, "model", "", "model for the agent (claude: --model, opencode: -m)")
	c.Flags().StringArrayVar(&tags, "tag", nil, "a tag the agent takes work by (repeatable)")
	c.Flags().StringVar(&task, "task", "", "assign this task to the agent as it starts (the work assign step); a refusal fails the command but leaves the agent running")
	return c
}

type agentRow struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	State string   `json:"state"`
	Tasks []string `json:"tasks"`
}

func newAgentLs(service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	var lt legacyTarget
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls WS",
		Short: "List a workspace's agents and what each is doing",
		Args:  workspaceOperands(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, _, err := splitWorkspace(cmd, "ls", &lt, args)
			if err != nil {
				return err
			}
			server, err := lookup.serverOf(cmd, ws, &lt)
			if err != nil {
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
			printRestartHint(cmd, ws, entries)
			return nil
		},
	}
	addLegacyTarget(cmd, &lt)
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func printRestartHint(cmd *cobra.Command, ws string, entries []workspace.AgentEntry) {
	var names []string
	for _, e := range entries {
		if e.Kind == "claude" && e.State == workspace.StateUnknown {
			names = append(names, e.Name)
		}
	}
	if len(names) == 0 {
		return
	}
	verb, recovery := "report", workspace.RecoveryLoop(ws, names)
	if len(names) == 1 {
		verb, recovery = "reports", workspace.RecoveryCommand(ws, names[0])
	}
	printf(cmd.ErrOrStderr(), "utena: agent ls: %s %s no status (a parked agent has none and wakes by itself); if Rex restarted, run: %s (this loses a parked agent's wake prompt)\n", strings.Join(names, ", "), verb, recovery)
}

func newAgentNamed(use, short string, act func(*workspace.Service, context.Context, string, string, string) (string, error), service *workspace.Service, lookup hostLookup) *cobra.Command {
	var lt legacyTarget
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  exactlyOne("WS.NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, name, _, err := splitAgent(cmd, strings.Fields(use)[0], &lt, args)
			if err != nil {
				return err
			}
			server, err := lookup.serverOf(cmd, ws, &lt)
			if err != nil {
				return err
			}
			name, err = act(service, cmd.Context(), server, ws, name)
			return finish(cmd, name, err)
		},
	}
	addLegacyTarget(cmd, &lt)
	return cmd
}

func newAgentLog(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var lt legacyTarget
	cmd := &cobra.Command{
		Use:   "log WS.NAME",
		Short: "Print what an agent's pane shows",
		Args:  exactlyOne("WS.NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, name, _, err := splitAgent(cmd, "log", &lt, args)
			if err != nil {
				return err
			}
			server, err := lookup.serverOf(cmd, ws, &lt)
			if err != nil {
				return err
			}
			screen, err := service.AgentLog(cmd.Context(), server, ws, name)
			if err != nil {
				return report(cmd, err)
			}
			printf(cmd.OutOrStdout(), "%s", screen)
			return nil
		},
	}
	addLegacyServer(cmd, &lt)
	return cmd
}

func newAgentAnswer(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var lt legacyTarget
	cmd := &cobra.Command{
		Use:   "answer WS.NAME TEXT",
		Short: "Type TEXT, exactly as given, into the dialog a blocked agent shows",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("WS.NAME and TEXT are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, name, rest, err := splitAgent(cmd, "answer", &lt, args)
			if err != nil {
				return err
			}
			server, err := lookup.serverOf(cmd, ws, &lt)
			if err != nil {
				return err
			}
			if err := service.AnswerAgent(cmd.Context(), server, ws, name, rest[0]); err != nil {
				return report(cmd, err)
			}
			return nil
		},
	}
	addLegacyServer(cmd, &lt)
	return cmd
}

func newAgentStop(service *workspace.Service, lookup hostLookup) *cobra.Command {
	return markDestructive(newAgentNamed("stop WS.NAME", "Stop an agent and keep its row on the utena server", (*workspace.Service).StopAgent, service, lookup))
}

func newAgentResume(service *workspace.Service, lookup hostLookup) *cobra.Command {
	return newAgentNamed("resume WS.NAME", "Start a stopped agent again with its conversation", (*workspace.Service).ResumeAgent, service, lookup)
}

func newAgentRm(service *workspace.Service, lookup hostLookup, claims workspace.Claims) *cobra.Command {
	remove := func(s *workspace.Service, ctx context.Context, server, ws, name string) (string, error) {
		return s.RemoveAgent(ctx, server, ws, name, claims)
	}
	return markDestructive(newAgentNamed("rm WS.NAME", "Stop an agent, free the tasks it holds and forget it", remove, service, lookup))
}
