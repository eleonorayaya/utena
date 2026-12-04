package workspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	exitParkNotWrapped = 40
	exitParkExists     = 41
	exitParkWrite      = 42
	exitParkKill       = 43
	exitNotParked      = 20
)

//go:embed park.sh
var ParkScript string

const parkedScript = `[ -f "$HOME/utena/workspaces/$1/.utena/park/$2" ] || exit 20`

func (s *Service) parked(ctx context.Context, target rex.Target, ws, name string) (bool, error) {
	err := s.client.RunScript(ctx, target, parkedScript, []string{ws, name})
	if err == nil {
		return true, nil
	}
	var exitErr *rex.ExitError
	if errors.As(err, &exitErr) && exitErr.Status == exitNotParked {
		return false, nil
	}
	return false, classifyStep("parked", err)
}

func hostFlag(server string) string {
	if server == "" {
		return ""
	}
	return " -S HOST"
}

func RecoveryCommand(server, ws, name string) string {
	flags := " -w " + ws + hostFlag(server)
	return "utena agent stop" + flags + " " + name + " && utena agent resume" + flags + " " + name
}

func RecoveryLoop(server, ws string, names []string) string {
	flags := " -w " + ws + hostFlag(server)
	return "for n in " + strings.Join(names, " ") + "; do utena agent stop" + flags + " \"$n\" && utena agent resume" + flags + " \"$n\" || break; done"
}

func alreadyParked(name string) error {
	return &Error{Code: ExitExists, Err: fmt.Errorf("park: %s is already parked", name)}
}

func (s *Service) ParkAgent(ctx context.Context, server, ws, name string, watch []string, prompt string) (string, error) {
	if err := checkNames(ws, name); err != nil {
		return "", err
	}
	if len(watch) == 0 {
		return "", usageError("the arguments of work watch are required")
	}
	for _, text := range append([]string{prompt}, watch...) {
		if strings.ContainsAny(text, "\r\n") {
			return "", usageError("the prompt and the watch arguments must be single lines")
		}
	}
	if strings.TrimSpace(prompt) == "" {
		return "", usageError("the prompt must not be empty")
	}
	target, records, err := s.agents(ctx, server, ws)
	if err != nil {
		return "", err
	}
	record, ok := findRecord(records, name)
	if !ok {
		return "", notAnAgent(ws, name)
	}
	if record.Kind != "claude" {
		return "", usageError("OpenCode agents can't be parked yet")
	}
	block, found, err := s.paneOf(ctx, target, name)
	if err != nil {
		return "", err
	}
	if !found {
		return "", &Error{Code: ExitNoHost, Err: fmt.Errorf("panes: %s is not running", name)}
	}
	statuses, err := s.client.ProgramStatus(ctx, target, block.BlockID)
	if err != nil {
		return "", classifyStep("status", err)
	}
	root, ok := rex.Root(statuses)
	if !ok {
		if parked, err := s.parked(ctx, target, ws, name); err != nil {
			return "", err
		} else if parked {
			return "", alreadyParked(name)
		}
	}
	if !ok || root.PID == 0 {
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("status: %s reports no status, so it has no process id to stop; if agent ls shows it unknown after a Rex restart, run: %s", name, RecoveryCommand(server, ws, name))}
	}
	args := append([]string{ws, name, strconv.Itoa(root.PID), record.ID}, watch...)
	err = s.client.RunScript(ctx, target, ParkScript, append(args, prompt))
	if err == nil {
		return name, nil
	}
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return "", classifyStep("park", err)
	}
	switch exitErr.Status {
	case exitParkNotWrapped:
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("park: %s was not started by the wrapper; restart it (agent stop, agent resume)", name)}
	case exitParkExists:
		return "", alreadyParked(name)
	case exitParkWrite:
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("park: could not write the request on the host; %s was not stopped", name)}
	case exitParkKill:
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("park: could not stop the process of %s; the request was removed", name)}
	}
	return "", classifyStep("park", err)
}

func (s *Service) ResumeAgent(ctx context.Context, server, ws, name string) (string, error) {
	if err := checkNames(ws, name); err != nil {
		return "", err
	}
	target, records, err := s.agents(ctx, server, ws)
	if err != nil {
		return "", err
	}
	record, ok := findRecord(records, name)
	if !ok {
		return "", notAnAgent(ws, name)
	}
	_, found, err := s.paneOf(ctx, target, name)
	if err != nil {
		return "", err
	}
	if found {
		if record.Kind == "claude" {
			parked, err := s.parked(ctx, target, ws, name)
			if err != nil {
				return "", err
			}
			if parked {
				return "", &Error{Code: ExitExists, Err: fmt.Errorf("panes: %s is parked; to wake it early run: %s", name, RecoveryCommand(server, ws, name))}
			}
		}
		if record.Kind == "claude" {
			return "", &Error{Code: ExitExists, Err: fmt.Errorf("panes: %s already has a pane; if agent ls shows it unknown after a Rex restart, run: %s", name, RecoveryCommand(server, ws, name))}
		}
		return "", &Error{Code: ExitExists, Err: fmt.Errorf("panes: %s is already running", name)}
	}
	if err := s.resumeAgents(ctx, target, ws, []AgentRecord{record}); err != nil {
		var resumeErr *ResumeError
		if errors.As(err, &resumeErr) && len(resumeErr.Failures) == 1 {
			return "", resumeErr.Failures[0].Err
		}
		return "", err
	}
	return name, nil
}
