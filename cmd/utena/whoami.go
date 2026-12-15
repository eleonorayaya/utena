package main

import (
	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newWhoami(e workCtx) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "whoami",
		Short: "Print who the utena server takes you for: person:NAME, or WS.NAME for an agent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			who, err := resolveCaller(cmd, e.lookup.env, caller{})
			if err != nil {
				printf(cmd.ErrOrStderr(), "utena: whoami: %v\n", err)
				return &exitCodeError{code: exitcode.Usage}
			}
			if err := repoConfigured(cmd, e.client); err != nil {
				return err
			}
			client := e.client
			if who.ws != "" {
				client = client.As(who.ws, who.agent, e.lookup.env.agentToken(who.ws, who.agent))
			}
			out, err := client.Whoami(cmd.Context())
			if err != nil {
				return repoFail(cmd, "whoami", err)
			}
			if asJSON {
				printJSON(cmd.OutOrStdout(), out)
				return nil
			}
			printf(cmd.OutOrStdout(), "%s\n", out.Principal)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of text")
	return cmd
}
