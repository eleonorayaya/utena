package main

import (
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newGrant(stderr io.Writer, client *api.Client, env environment) *cobra.Command {
	group := &cobra.Command{Use: "grant", Short: "Give, list and take back grants"}
	groupOnly(group, stderr)
	group.AddCommand(newGrantNew(client, env), newGrantLs(client, env), newGrantRm(client, env), newGrantCheck(client, env))
	return group
}

func grantClient(cmd *cobra.Command, step string, client *api.Client, env environment) (*api.Client, error) {
	who, err := resolveCaller(cmd, env, caller{})
	if err != nil {
		printf(cmd.ErrOrStderr(), "utena: grant %s: %v\n", step, err)
		return nil, &exitCodeError{code: exitcode.Usage}
	}
	if err := repoConfigured(cmd, client); err != nil {
		return nil, err
	}
	if who.ws == "" {
		return client, nil
	}
	return client.As(who.ws, who.agent, env.agentToken(who.ws, who.agent)), nil
}

func newGrantNew(client *api.Client, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "new PRINCIPAL GRANT",
		Short: "Give PRINCIPAL (person:NAME, WS.NAME or me) a copy of a grant you hold, GRANT being RESOURCE:SCOPE:ACTION",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("exactly two operands, PRINCIPAL and GRANT, are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := grantClient(cmd, "new", client, env)
			if err != nil {
				return err
			}
			g, err := c.AddGrant(cmd.Context(), args[0], args[1])
			if err != nil {
				return repoFail(cmd, "grant new", err)
			}
			printf(cmd.OutOrStdout(), "%s\n", g.ID)
			return nil
		},
	}
}

func newGrantLs(client *api.Client, env environment) *cobra.Command {
	var to, by string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List grants",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := grantClient(cmd, "ls", client, env)
			if err != nil {
				return err
			}
			grants, err := c.ListGrants(cmd.Context(), to, by)
			if err != nil {
				return repoFail(cmd, "grant ls", err)
			}
			if asJSON {
				if grants == nil {
					grants = []api.Grant{}
				}
				printJSON(cmd.OutOrStdout(), api.ListGrantsResponse{Grants: grants})
				return nil
			}
			rows := make([][]string, 0, len(grants))
			for _, g := range grants {
				rows = append(rows, []string{g.ID, g.Grant, g.To, g.By, g.From})
			}
			printTable(cmd.OutOrStdout(), []string{"ID", "GRANT", "TO", "BY", "FROM"}, rows)
			return nil
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "only grants held by PRINCIPAL")
	cmd.Flags().StringVar(&by, "by", "", "only grants made by PRINCIPAL")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newGrantCheck(client *api.Client, env environment) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Say which grants today's work needs and who lacks them; exit 1 if any would be refused",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := grantClient(cmd, "check", client, env)
			if err != nil {
				return err
			}
			rep, err := c.CheckGrants(cmd.Context())
			if err != nil {
				return repoFail(cmd, "grant check", err)
			}
			if rep.Lines == nil {
				rep.Lines = []api.GrantCheckLine{}
			}
			if asJSON {
				printJSON(cmd.OutOrStdout(), rep)
			} else {
				rows := make([][]string, 0, len(rep.Lines))
				for _, l := range rep.Lines {
					fix := ""
					if l.Fix != "" {
						fix = l.Fix
					}
					rows = append(rows, []string{l.Status, l.Principal, l.Grant, l.Why, fix})
				}
				printTable(cmd.OutOrStdout(), []string{"STATUS", "WHO", "GRANT", "WHY", "FIX"}, rows)
				printf(cmd.OutOrStdout(), "%d ok, %d would refuse\n", rep.OK, rep.Refuse)
			}
			if rep.Refuse > 0 {
				return &exitCodeError{code: exitcode.Failure}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newGrantRm(client *api.Client, env environment) *cobra.Command {
	return markDestructive(&cobra.Command{
		Use:   "rm GRANT_ID",
		Short: "Take back a grant you made, and the copies made from it",
		Args:  exactlyOne("GRANT_ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := grantClient(cmd, "rm", client, env)
			if err != nil {
				return err
			}
			if err := c.RemoveGrant(cmd.Context(), args[0]); err != nil {
				return repoFail(cmd, "grant rm", err)
			}
			return nil
		},
	})
}
