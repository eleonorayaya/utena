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
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/worklist"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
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
	opts := tui.Options{Work: work.NewClient(client), Root: worklist.New(), Routes: map[string]func(string) common.Page{"goal": func(id string) common.Page { return goalpage.New(id) }, "task": func(id string) common.Page { return taskpage.New(id) }}}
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
