package main

import (
	"context"
	"errors"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newTUI(stderr io.Writer, client *api.Client, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Open an interactive terminal view of the work",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			model, err := tuiSetup(cmd, stderr, client, env)
			if err != nil {
				return err
			}
			return runTUI(cmd, stderr, model)
		},
	}
}

func tuiSetup(cmd *cobra.Command, stderr io.Writer, client *api.Client, env environment) (*tuiModel, error) {
	if env.isTerminal == nil || !env.isTerminal() || env.lookupValue("TERM") == "dumb" {
		return nil, exitWith(stderr, exitcode.Usage, "tui: needs a terminal")
	}
	if err := repoConfigured(cmd, client); err != nil {
		return nil, err
	}
	list, err := client.ListWork(cmd.Context(), api.WorkQuery{})
	if err != nil {
		return nil, repoFail(cmd, "tui", err)
	}
	var opts tuiOptions
	if path, err := config.ThemePath(env.lookup, env.userConfigDir); err == nil {
		opts.theme, opts.warning = config.LoadTheme(path)
	}
	opts.noColor = env.lookupValue("NO_COLOR") != ""
	opts.ctx = cmd.Context()
	if env.userHomeDir != nil {
		opts.home, _ = env.userHomeDir()
	}
	opts.cwd, _ = os.Getwd()
	src := tuiSource{list: client.ListWork, show: client.ShowWork, readDoc: readLocalDoc, open: func(_ context.Context, u string) error {
		if env.openURL == nil {
			return errors.New("no way to open a link here")
		}
		return env.openURL(u)
	}, artifacts: client.ListArtifacts, readArtifact: readArtifactFrom(client)}
	model := newTUIModel(src, env.clock(), opts)
	model.load(list)
	return model, nil
}

func runTUI(cmd *cobra.Command, stderr io.Writer, model *tuiModel) error {
	_, err := tea.NewProgram(model, tea.WithContext(cmd.Context())).Run()
	switch {
	case err == nil:
		return nil
	case cmd.Context().Err() != nil || errors.Is(err, tea.ErrProgramKilled):
		return exitWith(stderr, repoExitFailed, "tui: cancelled")
	}
	return exitWith(stderr, repoExitFailed, "tui: %v", err)
}
