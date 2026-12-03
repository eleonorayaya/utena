package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/work"
)

type workSource func() (*work.Client, error)

var errNoWorkSource = errors.New("no source for the work client")

func (s workSource) client() (*work.Client, error) {
	if s == nil {
		return nil, errNoWorkSource
	}
	return s()
}

func newWorkSource(env environment, baseEnv []string) workSource {
	return func() (*work.Client, error) {
		path, err := config.Path(env.lookup, env.userConfigDir)
		if err != nil {
			return nil, err
		}
		var cfg config.Config
		if _, err := config.Load(path, &cfg); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		w := cfg.Work
		if w.NeedsHome() {
			if env.userHomeDir == nil {
				return nil, &setupError{msg: "work: find home directory: no lookup available; set it with utena config set work"}
			}
			home, err := env.userHomeDir()
			if err != nil {
				return nil, &setupError{msg: fmt.Sprintf("work: find home directory: %v; set it with utena config set work", err)}
			}
			w = w.Resolve(home)
		}
		w = w.Resolve("")
		if env.lookPath == nil {
			return nil, errors.New("find bd: no lookup available")
		}
		bdPath, err := env.lookPath("bd")
		if err != nil {
			return nil, fmt.Errorf("find bd: %w", err)
		}
		x, err := bd.NewExec(bdPath, w, baseEnv)
		if err != nil {
			return nil, err
		}
		if err := prepareWork(x, w, env.dial); err != nil {
			return nil, err
		}
		return work.NewClient(x, w.TimeoutValue()), nil
	}
}

func buildWorkClient(bdPath string, w config.Work, baseEnv []string) (*work.Client, error) {
	x, err := bd.NewExec(bdPath, w, baseEnv)
	if err != nil {
		return nil, err
	}
	return work.NewClient(x, w.TimeoutValue()), nil
}

func newProject(stderr io.Writer, client *api.Client, lookup hostLookup, source workSource) *cobra.Command {
	group := &cobra.Command{Use: "project", Short: "Name the projects work belongs to"}
	groupOnly(group, stderr)
	group.AddCommand(newProjectNew(client, lookup), newProjectLs(client, lookup, source), newProjectRm(client, lookup, source))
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
	cmd := &cobra.Command{
		Use:   "new NAME [--repo REPO]...",
		Short: "Name a project on this host, with the repos it uses",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			host, err := projectHost(cmd, client, lookup)
			if err != nil {
				return err
			}
			if _, err := client.AddProject(cmd.Context(), host, args[0], repos); err != nil {
				return repoFail(cmd, "project new", err)
			}
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&repos, "repo", nil, "a known repo the project uses (repeatable)")
	return cmd
}

func newProjectLs(client *api.Client, lookup hostLookup, source workSource) *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List this host's projects with their open, ready and blocked tasks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			host, err := projectHost(cmd, client, lookup)
			if err != nil {
				return err
			}
			projects, err := client.ListProjects(cmd.Context(), host)
			if err != nil {
				return repoFail(cmd, "project ls", err)
			}
			counts := make([][3]int, len(projects))
			var unavailable error
			if len(projects) > 0 {
				unavailable = projectCounts(cmd.Context(), source, projects, counts)
			}
			for i, p := range projects {
				open, ready, blocked := "-", "-", "-"
				if unavailable == nil {
					open, ready, blocked = fmt.Sprint(counts[i][0]), fmt.Sprint(counts[i][1]), fmt.Sprint(counts[i][2])
				}
				printf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\t%s\n", p.Name, open, ready, blocked, strings.Join(p.Repos, ","))
			}
			if unavailable != nil {
				printf(cmd.ErrOrStderr(), "utena: project ls: work counts unavailable: %v\n", unavailable)
				return &exitCodeError{code: exitcode.Other}
			}
			return nil
		},
	}
}

func projectCounts(ctx context.Context, source workSource, projects []api.Project, into [][3]int) error {
	wc, err := source.client()
	if err != nil {
		return err
	}
	for i, p := range projects {
		open, ready, blocked, err := wc.Counts(ctx, p.Name)
		if err != nil {
			return err
		}
		into[i] = [3]int{open, ready, blocked}
	}
	return nil
}

func newProjectRm(client *api.Client, lookup hostLookup, source workSource) *cobra.Command {
	return &cobra.Command{
		Use:   "rm NAME",
		Short: "Forget a project on the utena server, unless it still has open work",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			host, err := projectHost(cmd, client, lookup)
			if err != nil {
				return err
			}
			projects, err := client.ListProjects(cmd.Context(), host)
			if err != nil {
				return repoFail(cmd, "project rm", err)
			}
			known := false
			for _, p := range projects {
				known = known || p.Name == name
			}
			if !known {
				printf(cmd.ErrOrStderr(), "utena: project rm: project %s is not known on host %s\n", name, host)
				return &exitCodeError{code: repoExitNotFound}
			}
			live, err := liveItems(cmd.Context(), source, name)
			if err != nil {
				printf(cmd.ErrOrStderr(), "utena: project rm: cannot check the work of project %s: %v; nothing removed\n", name, err)
				return &exitCodeError{code: exitcode.Other}
			}
			if live > 0 {
				printf(cmd.ErrOrStderr(), "utena: project rm: project %s still has %d open items\n", name, live)
				return &exitCodeError{code: repoExitExists}
			}
			if err := client.RemoveProject(cmd.Context(), host, name); err != nil {
				return repoFail(cmd, "project rm", err)
			}
			return nil
		},
	}
}

func liveItems(ctx context.Context, source workSource, name string) (int, error) {
	wc, err := source.client()
	if err != nil {
		return 0, err
	}
	return wc.LiveItems(ctx, name)
}
