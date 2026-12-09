package main

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
)

func newWorkPause(e workCtx) *cobra.Command {
	var c caller
	cmd := &cobra.Command{
		Use:   "pause ID TEXT",
		Short: "Pause a task or a goal, with the reason (resume ends it)",
		Args:  exactlyTwo("ID", "TEXT"),
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "pause"
			if err := validateIDs(cmd, step, args[0]); err != nil {
				return err
			}
			if err := api.ValidateText("TEXT", args[1]); err != nil {
				return workUsage(cmd, step, "%v", err)
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			gate, err := id.client.PauseWork(cmd.Context(), args[0], args[1])
			if err != nil {
				return repoFail(cmd, "work "+step, err)
			}
			printf(cmd.OutOrStdout(), "%s\n", gate)
			return nil
		},
	}
	addCaller(cmd, &c)
	return cmd
}

func newWorkResume(e workCtx) *cobra.Command {
	var c caller
	var reason string
	cmd := &cobra.Command{
		Use:   "resume ID [--reason TEXT]",
		Short: "End the pause of a task or a goal",
		Args:  exactlyOne("ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.simple(cmd, "resume", c, args[0], func(ctx context.Context, client *api.Client) error {
				return client.ResumeWork(ctx, args[0], reason)
			}, func() error {
				if cmd.Flags().Changed("reason") {
					if err := api.ValidateText("REASON", reason); err != nil {
						return workUsage(cmd, "resume", "%v", err)
					}
				}
				return nil
			})
		},
	}
	addCaller(cmd, &c)
	cmd.Flags().StringVar(&reason, "reason", "", "why the work goes on")
	return cmd
}

// printPaused prints the paused line of work show: the reason and the id of the open pause.
func printPaused(out io.Writer, waiting []api.WorkItem) {
	for _, g := range waiting {
		if g.AwaitType == api.AwaitPause && g.Status != "closed" {
			printf(out, "paused: %s (%s)\n", g.Title, g.ID)
		}
	}
}

// pauseGate is the open pause the item waits on, among the items the list carries.
func pauseGate(it api.WorkItem, known map[string]api.WorkItem) (api.WorkItem, bool) {
	for _, id := range it.After {
		if g, ok := known[id]; ok && g.AwaitType == api.AwaitPause && g.Status != "closed" {
			return g, true
		}
	}
	return api.WorkItem{}, false
}

func paused(it api.WorkItem, known map[string]api.WorkItem) bool {
	_, ok := pauseGate(it, known)
	return ok
}

// pauseReason is the title of the open pause the item waits on, among the gates the list carries.
func pauseReason(it api.WorkItem, pauses map[string]api.WorkItem) string {
	for _, id := range it.After {
		if g, ok := pauses[id]; ok {
			return g.Title
		}
	}
	return ""
}
