package main

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func newAgentWatch(service *workspace.Service, lookup hostLookup) *cobra.Command {
	return &cobra.Command{
		Use:   "watch WS",
		Short: "Send each unwaited turn end of a workspace's agents to the agent's parent as a report; runs until stopped",
		Args:  exactlyOne("WS"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws := args[0]
			server, err := lookup.serverOf(cmd, ws, &legacyTarget{})
			if err != nil {
				return err
			}
			err = service.WatchTurns(cmd.Context(), server, ws, workspace.WatchOptions{
				Stderr: cmd.ErrOrStderr(),
				ServerOf: func(_ context.Context, other string) (string, error) {
					return lookup.serverOf(cmd, other, &legacyTarget{})
				},
			})
			if err != nil {
				return report(cmd, err)
			}
			return nil
		},
	}
}
