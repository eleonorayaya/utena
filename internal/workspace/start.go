package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

// The session's first terminal runs `true` and ends at once: Rex keeps a session with no
// windows, so the workspace has no idle shell tab and each agent's tab is the only one.
const startScript = `true`

const startCheckScript = `[ -d "$HOME/utena/workspaces/$1/docs" ] || exit 8`

func (s *Service) Start(ctx context.Context, target rex.Target, name string) (string, error) {
	id, err := s.startSession(ctx, target, name)
	if id == "" {
		return "", err
	}
	return name, err
}

// startSession starts workspace name and resumes its agents, and returns the ID of the session it made;
// the ID is empty when no session was left running. A resume failure comes with the ID.
func (s *Service) startSession(ctx context.Context, target rex.Target, name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", usageError("WS %q must match %s", name, namePattern)
	}
	if err := s.requireServer(); err != nil {
		return "", err
	}
	agents, err := s.api.ListAgents(ctx, name)
	if err != nil {
		if notFoundErr(err) {
			return "", &Error{Code: ExitNoHost, Err: fmt.Errorf("server: workspace %s is not on the utena server; run workspace new %s to add it", name, name)}
		}
		return "", serverError("server", err)
	}
	records := fromAPI(agents)
	target = rex.Target{Server: target.Server}

	sessions, err := s.client.ListSessions(ctx, target)
	if err != nil {
		return "", classifyStep("list", err)
	}
	for _, session := range sessions {
		if session.Label == name {
			return "", &Error{Code: ExitExists, Err: fmt.Errorf("list: workspace %s is already running", name)}
		}
	}

	id, err := s.client.NewSession(ctx, target, name, startScript, nil)
	if err != nil {
		if !errors.Is(err, rex.ErrReply) {
			return "", classifyStep("start", err)
		}
		if killErr := s.client.KillSession(ctx, target, name); killErr != nil {
			return "", &Error{Code: ExitRex, Err: fmt.Errorf("start: %w; the session labelled %s was left: %v", err, name, killErr)}
		}
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("start: %w", err)}
	}

	// Rex lets two callers create sessions with one label, and ids are time-ordered:
	// the earliest session keeps the label and a later one removes itself.
	if err := s.yieldToEarlier(ctx, target, name, id); err != nil {
		return "", err
	}

	sessionTarget := rex.Target{Session: id, Server: target.Server}
	err = s.client.RunScript(ctx, sessionTarget, startCheckScript, []string{name})
	if err == nil {
		// The settings file is written before any agent resumes, so every launch finds it.
		if err = writeSettings(ctx, s.client, sessionTarget, name); err != nil {
			if killErr := s.client.KillSession(ctx, target, id); killErr != nil {
				return "", &Error{Code: codeOf(err), Err: fmt.Errorf("%w; session %s was left: %v", err, id, killErr)}
			}
			return "", err
		}
		if err = s.startWatcher(ctx, sessionTarget, name); err != nil {
			if killErr := s.client.KillSession(ctx, target, id); killErr != nil {
				return "", &Error{Code: codeOf(err), Err: fmt.Errorf("%w; session %s was left: %v", err, id, killErr)}
			}
			return "", err
		}
		return id, s.resumeAgents(ctx, sessionTarget, name, records)
	}
	checkErr := classifyCheck(name, err)
	if killErr := s.client.KillSession(ctx, target, id); killErr != nil {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("%w; session %s was left: %v", checkErr, id, killErr)}
	}
	return "", checkErr
}

// yieldToEarlier kills session id and returns the "already running" error when another session labelled name was created before it.
func (s *Service) yieldToEarlier(ctx context.Context, target rex.Target, name, id string) error {
	sessions, err := s.client.ListSessions(ctx, target)
	if err != nil {
		return classifyStep("list", err)
	}
	if earliest, found := rex.EarliestSession(sessions, name); !found || earliest.SessionID == id {
		return nil
	}
	if err := s.client.KillSession(ctx, target, id); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("start: workspace %s was started by another command; session %s was left: %v", name, id, err)}
	}
	return &Error{Code: ExitExists, Err: fmt.Errorf("list: workspace %s is already running", name)}
}

type ResumeFailure struct {
	Name string
	Err  error
}

type ResumeError struct {
	Failures []ResumeFailure
}

func (e *ResumeError) Error() string {
	text := ""
	for i, failure := range e.Failures {
		if i > 0 {
			text += "; "
		}
		text += fmt.Sprintf("resume %s: %v", failure.Name, failure.Err)
	}
	return text
}

func (s *Service) resumeAgents(ctx context.Context, target rex.Target, ws string, records []AgentRecord) error {
	prepared := map[string]error{}
	var failures []ResumeFailure
	for _, record := range records {
		kind, _ := KindNamed(record.Kind)
		prepErr, done := prepared[kind.Name()]
		if !done {
			prepErr = kind.Prepare(ctx, s.client, target, ws)
			prepared[kind.Name()] = prepErr
		}
		if prepErr == nil {
			prepErr = s.resumeAgent(ctx, target, ws, kind, record)
		}
		if prepErr != nil {
			failures = append(failures, ResumeFailure{Name: record.Name, Err: prepErr})
		}
	}
	if len(failures) > 0 {
		return &ResumeError{Failures: failures}
	}
	return nil
}

func (s *Service) resumeAgent(ctx context.Context, target rex.Target, ws string, kind Kind, record AgentRecord) error {
	opts, err := parseLaunch(record.Launch)
	if err != nil {
		return err
	}
	if err := kind.CheckOptions(opts); err != nil {
		return err
	}
	stream, err := s.client.Subscribe(ctx, target)
	if err != nil {
		return classifyStep("start", err)
	}
	defer stream.Close()

	script, scriptArgs := kind.Resume(ws, record.Name, record.ID, opts)
	id, err := s.client.RunPane(ctx, target, record.Name, script, scriptArgs)
	if err != nil {
		return classifyStep("start", err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, s.limit)
	defer cancel()
	if err := kind.Ready(waitCtx, s.client, Pane{Target: target, ID: id, Events: stream}); err != nil {
		return readyError(ctx, waitCtx, record.Name, id, err)
	}
	return nil
}

func classifyCheck(name string, err error) error {
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) && exitErr.Status == exitScriptNoWorkspace {
		return &Error{Code: ExitNoHost, Err: fmt.Errorf("check: workspace %s not found", name)}
	}
	return classifyStep("check", err)
}

func classifyStep(step string, err error) error {
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return &Error{Code: ExitRex, Err: fmt.Errorf("%s: %w", step, err)}
	}
	return &Error{Code: clampStatus(exitErr.ExitCode()), Err: fmt.Errorf("%s: %w", step, err)}
}
