package main

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func newAgentSend(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var ws, server string
	cmd := &cobra.Command{
		Use:   "send -w WS [-S HOST] NAME PROMPT",
		Short: "Give an agent work and wait until its turn ends or it is stuck",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("NAME and PROMPT are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			turn, err := service.SendAgent(cmd.Context(), server, ws, args[0], args[1])
			return finishTurn(cmd, turn, err)
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	return cmd
}

func newAgentWait(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var ws, server string
	cmd := &cobra.Command{
		Use:   "wait -w WS [-S HOST] NAME",
		Short: "Wait until an agent's current turn ends",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			turn, err := service.WaitAgent(cmd.Context(), server, ws, args[0])
			return finishTurn(cmd, turn, err)
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	return cmd
}

func finishTurn(cmd *cobra.Command, turn workspace.Turn, err error) error {
	if err != nil {
		return report(cmd, err)
	}
	for _, line := range turn.Lines() {
		printf(cmd.OutOrStdout(), "%s\n", line)
	}
	if code := turn.ExitCode(); code != workspace.ExitDone {
		return &exitCodeError{code: code}
	}
	return nil
}
