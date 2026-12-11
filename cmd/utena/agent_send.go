package main

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func newAgentSend(service *workspace.Service, lookup hostLookup, claims *claimHook) *cobra.Command {
	var lt legacyTarget
	var follow followFlags
	cmd := &cobra.Command{
		Use:   "send [--timeout DURATION] [--no-wait] WS.NAME PROMPT",
		Short: "Give an agent work, or answer the dialog it is blocked on, and wait until the turn ends, it is blocked or stuck, or time runs out",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("WS.NAME and PROMPT are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := follow.options(cmd)
			if err != nil {
				return err
			}
			ws, name, rest, err := splitAgent(cmd, "send", &lt, args)
			if err != nil {
				return err
			}
			server, err := lookup.serverOf(cmd, ws, &lt)
			if err != nil {
				return err
			}
			turn, err := service.SendAgent(cmd.Context(), server, ws, name, rest[0], opts)
			return finishTurn(cmd, turn, err, claims, ws, name, "agent send")
		},
	}
	addLegacyTarget(cmd, &lt)
	follow.register(cmd, true)
	return cmd
}

type followFlags struct {
	limit  time.Duration
	oldFor time.Duration
	noWait bool
}

func (f *followFlags) register(cmd *cobra.Command, withFor bool) {
	cmd.Flags().DurationVar(&f.limit, "timeout", 0, "give up after DURATION (default: no deadline)")
	if withFor {
		cmd.Flags().DurationVar(&f.oldFor, "for", 0, "renamed --timeout")
		hideRenamedFlag(cmd, "for")
	}
	cmd.Flags().BoolVar(&f.noWait, "no-wait", false, "return once the text is typed and the turn has started, without waiting for the turn to end")
}

func (f *followFlags) options(cmd *cobra.Command) (workspace.FollowOptions, error) {
	name, limit := "--timeout", f.limit
	if cmd.Flags().Lookup("for") != nil && cmd.Flags().Changed("for") {
		if cmd.Flags().Changed("timeout") {
			return workspace.FollowOptions{}, errors.New("--for is now --timeout: give only --timeout")
		}
		warnRenamed(cmd, "--for", "--timeout")
		name, limit = "--for", f.oldFor
	}
	timed := cmd.Flags().Changed("timeout") || (cmd.Flags().Lookup("for") != nil && cmd.Flags().Changed("for"))
	if timed && limit <= 0 {
		return workspace.FollowOptions{}, errors.New(name + " must be greater than zero")
	}
	if timed && f.noWait {
		return workspace.FollowOptions{}, errors.New("--no-wait and " + name + " can't be combined: --no-wait does not wait")
	}
	return workspace.FollowOptions{For: limit, NoWait: f.noWait}, nil
}

func finishTurn(cmd *cobra.Command, turn workspace.Turn, err error, claims *claimHook, ws, name, step string) error {
	if err != nil {
		return report(cmd, err)
	}
	for _, line := range turn.Lines() {
		printf(cmd.OutOrStdout(), "%s\n", line)
	}
	if turn.State == "blocked" {
		blocked := name + " is blocked"
		if turn.Kind != "" {
			blocked += " (" + turn.Kind + ")"
		}
		printf(cmd.ErrOrStderr(), "utena: %s: %s: read its screen (utena agent log %s.%s), then answer it with utena agent send %s.%s TEXT\n", step, blocked, ws, name, ws, name)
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
