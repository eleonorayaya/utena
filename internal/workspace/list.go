package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	listLabel   = "UTENA-LS"
	beginMarker = "utena-ls-begin"
	endMarker   = "utena-ls-end"
	killTimeout = 10 * time.Second
)

const ListScript = `echo utena-ls-begin
for d in "$HOME"/utena/workspaces/*/; do
	[ -d "${d}docs" ] || continue
	n=${d%/}
	n=${n##*/}
	case $n in *[!a-z0-9-]*) continue ;; esac
	printf '%s\n' "$n"
done
echo utena-ls-end`

type Entry struct {
	Name    string
	Running bool
}

type SessionLeftError struct {
	Session string
	Err     error
}

func (e *SessionLeftError) Error() string {
	return fmt.Sprintf("kill: session %s was left: %v", e.Session, e.Err)
}

func (e *SessionLeftError) Unwrap() error { return e.Err }

func (s *Service) List(ctx context.Context, target rex.Target) ([]Entry, error) {
	target = rex.Target{Server: target.Server}

	sessions, err := s.client.ListSessions(ctx, target)
	if err != nil {
		return nil, classifyStep("list", err)
	}

	id, err := s.client.NewPlainSession(ctx, target, listLabel)
	if err != nil {
		if errors.Is(err, rex.ErrReply) {
			return nil, &Error{Code: ExitRex, Err: fmt.Errorf("new: %w; a session labelled %s may be left", err, listLabel)}
		}
		return nil, classifyStep("new", err)
	}

	names, err := s.readNames(ctx, rex.Target{Session: id, Server: target.Server})
	killErr := s.kill(ctx, target, id)
	if err != nil {
		if killErr != nil {
			return nil, &Error{Code: codeOf(err), Err: fmt.Errorf("%w; session %s was left: %v", err, id, killErr)}
		}
		return nil, err
	}

	running := make(map[string]bool, len(sessions))
	for _, session := range sessions {
		running[session.Label] = true
	}
	entries := make([]Entry, 0, len(names))
	for _, name := range names {
		entries = append(entries, Entry{Name: name, Running: running[name]})
	}
	if killErr != nil {
		return entries, &SessionLeftError{Session: id, Err: killErr}
	}
	return entries, nil
}

func (s *Service) readNames(ctx context.Context, target rex.Target) ([]string, error) {
	block, err := s.client.RunKeepOpen(ctx, target, ListScript, nil)
	if err != nil {
		if errors.Is(err, rex.ErrReply) {
			return nil, &Error{Code: ExitRex, Err: fmt.Errorf("run: %w", err)}
		}
		return nil, classifyStep("run", err)
	}
	if err := s.client.Wait(ctx, target, block); err != nil {
		return nil, &Error{Code: ExitRex, Err: fmt.Errorf("wait: %w", err)}
	}
	out, err := s.client.Capture(ctx, target, block)
	if err != nil {
		return nil, classifyStep("capture", err)
	}
	names, err := parseNames(out)
	if err != nil {
		return nil, &Error{Code: ExitRex, Err: fmt.Errorf("capture: %w", err)}
	}
	return names, nil
}

func (s *Service) kill(ctx context.Context, target rex.Target, id string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), killTimeout)
	defer cancel()
	return s.client.KillSession(ctx, target, id)
}

func codeOf(err error) int {
	var wsErr *Error
	if errors.As(err, &wsErr) {
		return wsErr.Code
	}
	return ExitRex
}

func parseNames(out string) ([]string, error) {
	begin, end := -1, -1
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		switch strings.TrimRight(line, "\r") {
		case beginMarker:
			if begin >= 0 {
				return nil, errors.New("listing has two begin markers")
			}
			begin = i
		case endMarker:
			if end >= 0 {
				return nil, errors.New("listing has two end markers")
			}
			end = i
		}
	}
	if begin < 0 || end < 0 {
		return nil, errors.New("listing has no begin or no end marker")
	}
	if end < begin {
		return nil, errors.New("listing has its end marker before its begin marker")
	}
	var names []string
	for _, line := range lines[begin+1 : end] {
		name := strings.TrimRight(line, "\r")
		if namePattern.MatchString(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
