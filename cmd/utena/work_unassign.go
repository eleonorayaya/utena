package main

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
)

func newWorkUnassign(e workCtx) *cobra.Command {
	var c caller
	var reason string
	cmd := &cobra.Command{
		Use:   "unassign ID [--reason TEXT]",
		Short: "Take an item back from whoever holds it, without cancelling it",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "unassign"
			if cmd.Flags().Changed("reason") {
				if err := api.ValidateText("REASON", reason); err != nil {
					return workUsage(cmd, step, "%v", err)
				}
			}
			return e.simple(cmd, step, c, args[0], func(ctx context.Context, client *api.Client) error {
				return client.UnassignWork(ctx, args[0], reason)
			}, func() error { return nil })
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&reason, "reason", "", "why the item is taken back; kept as a note on it")
	return cmd
}
