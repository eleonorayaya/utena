package main

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/workspace"
)

type paneFlags struct {
	ws     string
	server string
	block  string
}

func (f *paneFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&f.server, "S", "S", "", "rex server")
}

func (f *paneFlags) registerBlock(cmd *cobra.Command) {
	f.register(cmd)
	cmd.Flags().StringVarP(&f.block, "b", "b", "", "pane label or block ID (required)")
}

func newPane(service *workspace.Service, lookup hostLookup, stderr io.Writer) *cobra.Command {
	group := &cobra.Command{Use: "pane", Short: "Run programs in a workspace's panes"}
	groupOnly(group, stderr)
	group.AddCommand(newPaneRun(service, lookup), newPaneSend(service, lookup), newPaneCapture(service, lookup), newPaneLs(service, lookup), newPaneRm(service, lookup))
	return group
}

func newPaneRun(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var f paneFlags
	var label string
	cmd := &cobra.Command{
		Use:   "run -w WS [-S HOST] --label L [-- COMMAND...]",
		Short: "Start a program in a new pane of a running workspace",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &f.server); err != nil {
				return err
			}
			name, err := service.PaneRun(cmd.Context(), f.server, f.ws, label, args)
			return finish(cmd, name, err)
		},
	}
	f.register(cmd)
	cmd.Flags().StringVar(&label, "label", "", "pane label (required)")
	return cmd
}

func newPaneSend(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var f paneFlags
	cmd := &cobra.Command{
		Use:   "send -w WS [-S HOST] -b L [--] TEXT",
		Short: "Type text into a pane",
		Args:  exactlyOne("TEXT"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &f.server); err != nil {
				return err
			}
			if err := service.PaneSend(cmd.Context(), f.server, f.ws, f.block, args[0]); err != nil {
				return report(cmd, err)
			}
			return nil
		},
	}
	f.registerBlock(cmd)
	return cmd
}

func newPaneCapture(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var f paneFlags
	cmd := &cobra.Command{
		Use:   "capture -w WS [-S HOST] -b L",
		Short: "Print a pane's screen",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &f.server); err != nil {
				return err
			}
			screen, err := service.PaneCapture(cmd.Context(), f.server, f.ws, f.block)
			if err != nil {
				return report(cmd, err)
			}
			printf(cmd.OutOrStdout(), "%s", screen)
			return nil
		},
	}
	f.registerBlock(cmd)
	return cmd
}

func newPaneLs(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var f paneFlags
	cmd := &cobra.Command{
		Use:   "ls -w WS [-S HOST]",
		Short: "List a workspace's panes and their status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &f.server); err != nil {
				return err
			}
			entries, err := service.PaneList(cmd.Context(), f.server, f.ws)
			if err != nil {
				return report(cmd, err)
			}
			for _, e := range entries {
				printf(cmd.OutOrStdout(), "%s\t%s\n", e.Label, e.State)
			}
			return nil
		},
	}
	f.register(cmd)
	return cmd
}

func newPaneRm(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var f paneFlags
	cmd := &cobra.Command{
		Use:   "rm -w WS [-S HOST] -b L",
		Short: "Close a pane and stop its program",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &f.server); err != nil {
				return err
			}
			if err := service.PaneRemove(cmd.Context(), f.server, f.ws, f.block); err != nil {
				return report(cmd, err)
			}
			return nil
		},
	}
	f.registerBlock(cmd)
	return cmd
}
