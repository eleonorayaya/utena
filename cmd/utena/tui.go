package main

import (
	"errors"
	"io"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/tui"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/goalpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/needs"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/worklist"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

func newTUI(stderr io.Writer, client *api.Client, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Open an interactive terminal view of the work",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runTUI(cmd, stderr, client, env)
		},
	}
}

func runTUI(cmd *cobra.Command, stderr io.Writer, client *api.Client, env environment) error {
	if env.isTerminal == nil || !env.isTerminal() || env.lookupValue("TERM") == "dumb" {
		return exitWith(stderr, exitcode.Usage, "tui: needs a terminal")
	}
	// Without a host the projects cannot be read; the store keeps the error and the new-goal dialog has none to offer.
	host, _ := hostLookup{stderr: stderr, env: env}.ownHost()
	opts := tui.Options{
		Work: work.NewClient(client), Artifacts: artifacts.NewClient(client), Projects: projects.NewClient(client, host),
		Root: func(s *store.Stores, t *theme.Theme) common.Page { return worklist.New(s.Work, s.Projects, t) },
		Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
			"needs": func(_ string, s *store.Stores, t *theme.Theme) common.Page { return needs.New(s.Work, t) },
			"goal": func(id string, s *store.Stores, t *theme.Theme) common.Page {
				return goalpage.New(id, s.Work, t)
			},
			"task": func(id string, s *store.Stores, t *theme.Theme) common.Page {
				return taskpage.New(id, s.Work, s.Artifacts, t)
			},
		},
	}
	if path, err := config.ThemePath(env.lookup, env.userConfigDir); err == nil {
		opts.Theme, opts.Warning = config.LoadTheme(path)
	}
	opts.NoColor = env.lookupValue("NO_COLOR") != ""
	_, err := tea.NewProgram(tui.New(opts), tea.WithContext(cmd.Context())).Run()
	switch {
	case err == nil:
		return nil
	case cmd.Context().Err() != nil || errors.Is(err, tea.ErrProgramKilled):
		return exitWith(stderr, repoExitFailed, "tui: cancelled")
	}
	return exitWith(stderr, repoExitFailed, "tui: %v", err)
}
