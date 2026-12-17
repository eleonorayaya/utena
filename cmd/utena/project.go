package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newProject(stderr io.Writer, client *api.Client, lookup hostLookup) *cobra.Command {
	group := &cobra.Command{Use: "project", Short: "Name the projects work belongs to"}
	groupOnly(group, stderr)
	group.AddCommand(newProjectNew(client, lookup), newProjectLs(client, lookup), newProjectRm(client, lookup))
	return group
}

func projectHost(cmd *cobra.Command, client *api.Client, lookup hostLookup) (string, error) {
	if err := repoConfigured(cmd, client); err != nil {
		return "", err
	}
	host, err := lookup.ownHost()
	if err != nil {
		return "", err
	}
	if host == "" {
		return "", exitWith(cmd.ErrOrStderr(), exitcode.Usage, "no host for the project: run utena config set host NAME")
	}
	return host, nil
}

func newProjectNew(client *api.Client, lookup hostLookup) *cobra.Command {
	var repos []string
	var prefix string
	cmd := &cobra.Command{
		Use:   "new NAME [--prefix PREFIX] [--repo REPO]...",
		Short: "Name a project on this host, with the repos it uses",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			host, err := projectHost(cmd, client, lookup)
			if err != nil {
				return err
			}
			if _, err := client.AddProject(cmd.Context(), host, args[0], prefix, repos); err != nil {
				return repoFail(cmd, "project new", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&prefix, "prefix", "", "the prefix of the project's goal ids (default NAME; utena is ut)")
	cmd.Flags().StringArrayVar(&repos, "repo", nil, "a known repo the project uses (repeatable)")
	return cmd
}

func newProjectLs(client *api.Client, lookup hostLookup) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List this host's projects with their open, ready and blocked tasks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			host, err := projectHost(cmd, client, lookup)
			if err != nil {
				return err
			}
			list, err := client.ListProjectsWithCounts(cmd.Context(), host)
			if err != nil {
				return repoFail(cmd, "project ls", err)
			}
			if asJSON {
				if list.Projects == nil {
					list.Projects = []api.Project{}
				}
				if list.WorkError != "" {
					for i := range list.Projects {
						list.Projects[i].Open, list.Projects[i].Ready, list.Projects[i].Blocked = nil, nil, nil
					}
				}
				printJSON(cmd.OutOrStdout(), list)
			} else {
				rows := make([][]string, 0, len(list.Projects))
				for _, p := range list.Projects {
					open, ready, blocked := "-", "-", "-"
					if list.WorkError == "" && p.Open != nil && p.Ready != nil && p.Blocked != nil {
						open, ready, blocked = fmt.Sprint(*p.Open), fmt.Sprint(*p.Ready), fmt.Sprint(*p.Blocked)
					}
					rows = append(rows, []string{p.Name, open, ready, blocked, joinOrDash(p.Repos)})
				}
				printTable(cmd.OutOrStdout(), []string{"NAME", "OPEN", "READY", "BLOCKED", "REPOS"}, rows)
			}
			if list.WorkError != "" {
				printf(cmd.ErrOrStderr(), "utena: project ls: work counts unavailable: %s\n", list.WorkError)
				return &exitCodeError{code: exitcode.Other}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newProjectRm(client *api.Client, lookup hostLookup) *cobra.Command {
	return markDestructive(&cobra.Command{
		Use:   "rm NAME",
		Short: "Forget a project on the utena server, unless it still has open work",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			host, err := projectHost(cmd, client, lookup)
			if err != nil {
				return err
			}
			if err := client.RemoveProject(cmd.Context(), host, args[0]); err != nil {
				return repoFail(cmd, "project rm", err)
			}
			return nil
		},
	})
}
