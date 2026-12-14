package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/tui"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func newTUI(stderr io.Writer, client *api.Client, env environment, service *workspace.Service) *cobra.Command {
	var next bool
	c := &cobra.Command{
		Use:   "tui",
		Short: "Open an interactive terminal view of the work",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if next {
				return runNextTUI(cmd, stderr, client, env)
			}
			model, err := tuiSetup(cmd, stderr, client, env)
			if err != nil {
				return err
			}
			model.src.agentStates = tuiAgentStates(cmd, service, hostLookup{stderr: io.Discard, env: env})
			return runTUI(cmd, stderr, model)
		},
	}
	c.Flags().BoolVar(&next, "next", false, "open the new TUI (work in progress)")
	_ = c.Flags().MarkHidden("next")
	return c
}

// runNextTUI opens the new TUI frame (internal/tui); the old one stays the default until the cutover.
func runNextTUI(cmd *cobra.Command, stderr io.Writer, client *api.Client, env environment) error {
	if env.isTerminal == nil || !env.isTerminal() || env.lookupValue("TERM") == "dumb" {
		return exitWith(stderr, exitcode.Usage, "tui: needs a terminal")
	}
	if err := repoConfigured(cmd, client); err != nil {
		return err
	}
	visit := lastVisitPath(env)
	opts := tui.Options{}
	opts.Root = tui.NewToday(tui.TodayOptions{
		List: func(ctx context.Context) (api.WorkListResponse, error) {
			return client.ListWork(ctx, api.WorkQuery{All: true})
		},
		Since: readLastVisit(visit),
		Now:   env.clock(),
		Ctx:   cmd.Context(),
	})
	defer func() { writeLastVisit(visit, env.clock()()) }()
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

func tuiSetup(cmd *cobra.Command, stderr io.Writer, client *api.Client, env environment) (*tuiModel, error) {
	if env.isTerminal == nil || !env.isTerminal() || env.lookupValue("TERM") == "dumb" {
		return nil, exitWith(stderr, exitcode.Usage, "tui: needs a terminal")
	}
	if err := repoConfigured(cmd, client); err != nil {
		return nil, err
	}
	list, err := tuiListWork(client)(cmd.Context(), api.WorkQuery{})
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
	opts.editor = strings.TrimSpace(env.lookupValue("VISUAL"))
	if opts.editor == "" {
		opts.editor = strings.TrimSpace(env.lookupValue("EDITOR"))
	}
	src := tuiSource{list: tuiListWork(client), show: client.ShowWork, readDoc: readLocalDoc, answer: tuiAnswerWith(client), changeNote: tuiChangeNote(client), addNote: client.AddWorkNote, create: client.NewWork, retitle: client.RetitleWork, cancel: client.CancelWork, open: func(_ context.Context, u string) error {
		if env.openURL == nil {
			return errors.New("no way to open a link here")
		}
		return env.openURL(u)
	}, edit: editInEditor, artifacts: client.ListArtifacts, readArtifact: readArtifactFrom(client)}
	model := newTUIModel(src, env.clock(), opts)
	model.load(list)
	return model, nil
}

// tuiAgentStates is what agent ls reads for a workspace: the host that holds it, then its agents' states.
// The lookup writes nothing: the TUI owns the screen.
func tuiAgentStates(cmd *cobra.Command, service *workspace.Service, lookup hostLookup) func(context.Context, string) (map[string]string, error) {
	return func(ctx context.Context, ws string) (map[string]string, error) {
		server, err := lookup.serverOf(cmd, ws, &legacyTarget{})
		if err != nil {
			return nil, err
		}
		entries, err := service.ListAgents(ctx, server, ws)
		if err != nil {
			return nil, err
		}
		states := map[string]string{}
		for _, e := range entries {
			states[ws+"."+e.Name] = e.State
		}
		return states, nil
	}
}

// tuiChangeNote edits a note, or removes it when text is nil.
func tuiChangeNote(client *api.Client) func(context.Context, string, int, *string) error {
	return func(ctx context.Context, id string, n int, text *string) error {
		if text == nil {
			return client.RemoveWorkNote(ctx, id, n)
		}
		return client.EditWorkNote(ctx, id, n, *text)
	}
}

// tuiListWork is the list the TUI draws: the default list plus the tasks waiting on my approval.
func tuiListWork(client *api.Client) func(context.Context, api.WorkQuery) (api.WorkListResponse, error) {
	return func(ctx context.Context, q api.WorkQuery) (api.WorkListResponse, error) {
		list, err := client.ListWork(ctx, q)
		if err != nil {
			return list, err
		}
		mine, err := client.ListWork(ctx, api.WorkQuery{Approver: "me", Done: true})
		if err != nil {
			return list, err
		}
		list.ToApprove = mine.Items
		list.ClosedTasks = closedTasksOfEmptyGoals(ctx, client, list)
		return list, nil
	}
}

// closedTasksOfEmptyGoals reads the closed tasks of the goals that list no open task, with one more call
// that is made only when such a goal exists. A failed call, or a goal whose closed tasks fall past the
// server's limit (W4), leaves that goal as "no tasks": the answer is a word on a row, not worth a failed poll.
func closedTasksOfEmptyGoals(ctx context.Context, client *api.Client, list api.WorkListResponse) []api.WorkItem {
	hasTask := map[string]bool{}
	var empty []string
	for _, it := range list.Items {
		if it.Parent != "" {
			hasTask[it.Parent] = true
		}
	}
	for _, it := range list.Items {
		if it.Type == "goal" && !hasTask[it.ID] {
			empty = append(empty, it.ID)
		}
	}
	if len(empty) == 0 {
		return nil
	}
	all, err := client.ListWork(ctx, api.WorkQuery{All: true})
	if err != nil {
		return nil
	}
	var out []api.WorkItem
	for _, it := range all.Items {
		if it.Status == "closed" && slices.Contains(empty, it.Parent) {
			out = append(out, it)
		}
	}
	return out
}

// tuiAnswerWith sends an approval (approve -> work approve) or a request for changes (work send-back).
func tuiAnswerWith(client *api.Client) func(context.Context, string, string, string) error {
	return func(ctx context.Context, id, answer, text string) error {
		switch answer {
		case tuiAnswerApproved:
			return client.ApproveWork(ctx, id, text)
		case tuiAnswerDone:
			return client.DoneWork(ctx, id, text)
		case tuiAnswerPause:
			_, err := client.PauseWork(ctx, id, text)
			return err
		}
		return client.SendBackWork(ctx, id, text)
	}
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
