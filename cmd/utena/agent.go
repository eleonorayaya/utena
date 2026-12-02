package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func newAgentRun(service *workspace.Service, lookup hostLookup) *cobra.Command {
	var ws, server, kind string
	cmd := &cobra.Command{
		Use:   "run -w WS [-S HOST] [--kind claude|crush] NAME [PROMPT]",
		Short: "Start a coding agent in a running workspace",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 1 || len(args) > 2 {
				return errors.New("NAME and at most one PROMPT are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			var k workspace.Kind
			switch kind {
			case "claude":
				k = workspace.Claude{}
			case "crush":
				k = workspace.Crush{}
			default:
				return fmt.Errorf("--kind must be claude or crush, got %q", kind)
			}
			prompt := ""
			if len(args) == 2 {
				prompt = args[1]
			}
			name, err := service.RunAgent(cmd.Context(), server, ws, args[0], prompt, k)
			return finish(cmd, name, err)
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	cmd.Flags().StringVar(&kind, "kind", "claude", "agent kind: claude or crush")
	return cmd
}
