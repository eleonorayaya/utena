package main

import (
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

const (
	repoExitExists   = 1
	repoExitUsage    = 2
	repoExitNotFound = 3
	repoExitFailed   = 4
	repoExitForbid   = 20
)

func newRepo(stderr io.Writer, client *api.Client) *cobra.Command {
	group := &cobra.Command{Use: "repo", Short: "Add, list and remove known repos"}
	groupOnly(group, stderr)
	group.AddCommand(newRepoNew(client), renamedCommand(func() *cobra.Command { return newRepoNew(client) }, "add", "repo add", "repo new"), newRepoLs(client), newRepoRm(client))
	return group
}

func repoFail(cmd *cobra.Command, step string, err error) error {
	printf(cmd.ErrOrStderr(), "utena: %s: %v\n", step, err)
	var capture *captureError
	if errors.As(err, &capture) {
		return &exitCodeError{code: exitcode.Failure}
	}
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return &exitCodeError{code: repoExitFailed}
	}
	switch apiErr.Category {
	case apperror.Conflict:
		return &exitCodeError{code: repoExitExists}
	case apperror.Invalid:
		return &exitCodeError{code: repoExitUsage}
	case apperror.NotFound:
		return &exitCodeError{code: repoExitNotFound}
	case apperror.Forbidden:
		return &exitCodeError{code: repoExitForbid}
	}
	return &exitCodeError{code: repoExitFailed}
}

func repoConfigured(cmd *cobra.Command, client *api.Client) error {
	if err := client.Configured(); err != nil {
		printf(cmd.ErrOrStderr(), "utena: %v\n", err)
		var coded *codedError
		if errors.As(err, &coded) {
			return &exitCodeError{code: coded.code}
		}
		return &exitCodeError{code: repoExitUsage}
	}
	return nil
}

func newRepoNew(client *api.Client) *cobra.Command {
	return &cobra.Command{
		Use:   "new NAME URL",
		Short: "Add a known repo",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("exactly two operands, NAME and URL, are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := repoConfigured(cmd, client); err != nil {
				return err
			}
			if _, err := client.AddRepo(cmd.Context(), args[0], args[1]); err != nil {
				return repoFail(cmd, "new", err)
			}
			return nil
		},
	}
}

func newRepoLs(client *api.Client) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List known repos",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := repoConfigured(cmd, client); err != nil {
				return err
			}
			repos, err := client.ListRepos(cmd.Context())
			if err != nil {
				return repoFail(cmd, "ls", err)
			}
			if asJSON {
				if repos == nil {
					repos = []api.Repo{}
				}
				printJSON(cmd.OutOrStdout(), api.ListReposResponse{Repos: repos})
				return nil
			}
			rows := make([][]string, 0, len(repos))
			for _, r := range repos {
				rows = append(rows, []string{r.Name, r.URL})
			}
			printTable(cmd.OutOrStdout(), []string{"NAME", "URL"}, rows)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newRepoRm(client *api.Client) *cobra.Command {
	return markDestructive(&cobra.Command{
		Use:   "rm NAME",
		Short: "Forget a known repo, unless workspaces use it",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := repoConfigured(cmd, client); err != nil {
				return err
			}
			if err := client.RemoveRepo(cmd.Context(), args[0]); err != nil {
				return repoFail(cmd, "rm", err)
			}
			return nil
		},
	})
}
