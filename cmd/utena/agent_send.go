package main

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func newAgentSend(service *workspace.Service, lookup hostLookup, claims *claimHook) *cobra.Command {
	var ws, server string
	var follow followFlags
	cmd := &cobra.Command{
		Use:   "send -w WS [-S HOST] [--timeout DURATION] [--stuck DURATION] NAME PROMPT",
		Short: "Wait for an agent's current turn, give it work and wait until that turn ends, time runs out or it is stuck",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("NAME and PROMPT are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := follow.options(cmd)
			if err != nil {
				return err
			}
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			turn, err := service.SendAgent(cmd.Context(), server, ws, args[0], args[1], opts)
			return finishTurn(cmd, turn, err, claims, ws, args[0], "agent send")
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	follow.register(cmd)
	return cmd
}

func newAgentWait(service *workspace.Service, lookup hostLookup, claims *claimHook) *cobra.Command {
	var ws, server string
	var follow followFlags
	cmd := &cobra.Command{
		Use:   "wait -w WS [-S HOST] [--timeout DURATION] [--stuck DURATION] NAME",
		Short: "Wait until an agent's current turn ends",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := follow.options(cmd)
			if err != nil {
				return err
			}
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			turn, err := service.WaitAgent(cmd.Context(), server, ws, args[0], opts)
			return finishTurn(cmd, turn, err, claims, ws, args[0], "agent wait")
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	follow.register(cmd)
	return cmd
}

type followFlags struct {
	limit  time.Duration
	oldFor time.Duration
	stuck  time.Duration
}

func (f *followFlags) register(cmd *cobra.Command) {
	cmd.Flags().DurationVar(&f.limit, "timeout", 0, "give up after DURATION (default: no deadline)")
	cmd.Flags().DurationVar(&f.oldFor, "for", 0, "renamed --timeout")
	hideRenamedFlag(cmd, "for")
	cmd.Flags().DurationVar(&f.stuck, "stuck", workspace.DefaultStuck, "give up when the pane shows no progress for DURATION (20 times that while a background process, subagent or running tool is registered); 0 turns it off")
}

func (f *followFlags) options(cmd *cobra.Command) (workspace.FollowOptions, error) {
	name, limit := "--timeout", f.limit
	if cmd.Flags().Changed("for") {
		if cmd.Flags().Changed("timeout") {
			return workspace.FollowOptions{}, errors.New("--for is now --timeout: give only --timeout")
		}
		warnRenamed(cmd, "--for", "--timeout")
		name, limit = "--for", f.oldFor
	}
	if (cmd.Flags().Changed("timeout") || cmd.Flags().Changed("for")) && limit <= 0 {
		return workspace.FollowOptions{}, errors.New(name + " must be greater than zero")
	}
	if f.stuck < 0 {
		return workspace.FollowOptions{}, errors.New("--stuck must not be negative")
	}
	return workspace.FollowOptions{For: limit, Stuck: f.stuck}, nil
}

func finishTurn(cmd *cobra.Command, turn workspace.Turn, err error, claims *claimHook, ws, name, step string) error {
	if err != nil {
		return report(cmd, err)
	}
	for _, line := range turn.Lines() {
		printf(cmd.OutOrStdout(), "%s\n", line)
	}
	if turn.State == "blocked" && step == "agent send" {
		blocked := name + " is blocked"
		if turn.Kind != "" {
			blocked += " (" + turn.Kind + ")"
		}
		printf(cmd.ErrOrStderr(), "utena: %s: %s: read its pane (utena pane capture -w %s -b %s), answer it (utena pane send), then utena agent wait -w %s %s\n", step, blocked, ws, name, ws, name)
	}
	if turn.State == "stuck" && cmd.Context().Err() == nil {
		tagged, markErr := claims.MarkStuck(cmd.Context(), ws, name, turn.Msg)
		switch {
		case markErr != nil:
			printf(cmd.ErrOrStderr(), "utena: %s: the stuck agent's claimed tasks were not tagged: %v\n", step, markErr)
		case len(tagged) > 0:
			printf(cmd.ErrOrStderr(), "utena: %s: tagged %s stuck\n", step, strings.Join(tagged, " "))
		}
	}
	if code := turn.ExitCode(); code != workspace.ExitDone {
		return &exitCodeError{code: code}
	}
	return nil
}
