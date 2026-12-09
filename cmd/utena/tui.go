package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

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
	opts.editor = strings.TrimSpace(env.lookupValue("EDITOR"))
	src := tuiSource{list: client.ListWork, show: client.ShowWork, readDoc: readLocalDoc, answer: tuiAnswerPending, open: func(_ context.Context, u string) error {
		if env.openURL == nil {
			return errors.New("no way to open a link here")
		}
		return env.openURL(u)
	}, edit: editInEditor, artifacts: client.ListArtifacts, readArtifact: readArtifactFrom(client)}
	model := newTUIModel(src, env.clock(), opts)
	model.load(list)
	return model, nil
}

// tuiAnswerPending stands in for the answer call until the approval verbs (work approve, work
// send-back) land with the work model: the sign-off answer API is gone.
func tuiAnswerPending(context.Context, string, string, string) error {
	return errors.New("answering from the TUI follows the approval model: use utena work approve ID or utena work send-back ID --reason TEXT")
}

func editInEditor(_ context.Context, editor, text string) tea.Cmd {
	fields := strings.Fields(editor)
	if len(fields) == 0 {
		return func() tea.Msg { return tuiEditMsg{err: errors.New("EDITOR is empty")} }
	}
	f, err := os.CreateTemp("", "utena-answer-*.md")
	if err != nil {
		return func() tea.Msg { return tuiEditMsg{err: err} }
	}
	path := f.Name()
	_, werr := f.WriteString(text)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		return func() tea.Msg { return tuiEditMsg{err: werr} }
	}
	cmd := exec.Command(fields[0], append(fields[1:], path)...)
	return tea.ExecProcess(cmd, func(runErr error) tea.Msg {
		defer func() { _ = os.Remove(path) }()
		if runErr != nil {
			return tuiEditMsg{err: runErr}
		}
		data, err := os.ReadFile(path)
		return tuiEditMsg{text: string(data), err: err}
	})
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
