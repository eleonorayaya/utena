package workspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	exitParkWrite = 42
	exitNotParked = 20
)

//go:embed park.sh
var ParkScript string

const (
	parkedScript     = `[ -f "$HOME/utena/workspaces/$1/.utena/park/$2" ] || exit 20`
	parkRemoveScript = `rm -f "$HOME/utena/workspaces/$1/.utena/park/$2"`
)

func (s *Service) parked(ctx context.Context, target rex.Target, ws, name string) (bool, error) {
	err := s.client.RunScript(ctx, target, parkedScript, []string{ws, name})
	if err == nil {
		return true, nil
	}
	if exitStatus(err, exitNotParked) {
		return false, nil
	}
	return false, classifyStep("parked", err)
}

func agentFlags(hostGiven bool, ws string) string {
	flags := " -w " + ws
	if hostGiven {
		flags += " -S HOST"
	}
	return flags
}

func ResumeCommand(hostGiven bool, ws, name string) string {
	return "utena agent resume" + agentFlags(hostGiven, ws) + " " + name
}

func exitStatus(err error, want int) bool {
	var exitErr *rex.ExitError
	return errors.As(err, &exitErr) && exitErr.Status == want
}

func RecoveryCommand(hostGiven bool, ws, name string) string {
	flags := agentFlags(hostGiven, ws)
	return "utena agent stop" + flags + " " + name + " && utena agent resume" + flags + " " + name
}

func RecoveryLoop(hostGiven bool, ws string, names []string) string {
	return "for n in " + strings.Join(names, " ") + "; do " + RecoveryCommand(hostGiven, ws, "\"$n\"") + " || break; done"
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
	root, ok, err := s.rootOf(ctx, target, block.BlockID)
	if err != nil {
		return "", err
	}
	if !ok {
		if parked, err := s.parked(ctx, target, ws, name); err != nil {
			return "", err
		} else if parked {
			return "", alreadyParked(name)
		}
		return "", &Error{Code: ExitRex, Err: fmt.Errorf("park: %s reports no status; if agent ls shows it unknown after a Rex restart, run: %s", name, RecoveryCommand(server != "", ws, name))}
	}
	if root.State == "blocked" {
		return "", parkBlocked(name, root)
	}
	if err := s.writeRequest(ctx, target, ws, name, watch, prompt); err != nil {
		return "", err
	}
	root, ok, err = s.rootOf(ctx, target, block.BlockID)
	if err != nil {
		return "", s.withdraw(ctx, target, ws, name, err)
	}
	if ok {
		if root.State == "blocked" {
			return "", s.withdraw(ctx, target, ws, name, parkBlocked(name, root))
		}
		if err := s.typeExit(ctx, target, block.BlockID, name); err != nil {
			return "", s.withdraw(ctx, target, ws, name, err)
		}
	}
	if err := s.awaitExit(ctx, target, block.BlockID, name); err != nil {
		return "", err
	}
	if err := sleepFor(ctx, pollInterval(s.limit)); err != nil {
		return "", classifyStep("panes", err)
	}
	if _, found, err := s.paneOf(ctx, target, name); err != nil {
		return "", err
	} else if !found {
		cause := &Error{Code: ExitRex, Err: fmt.Errorf("park: %s was ended, not parked: its pane closed with claude (it has no wrapper loop); run: %s", name, ResumeCommand(server != "", ws, name))}
		return "", s.withdraw(ctx, target, ws, name, cause)
	}
	return name, nil
}

func parkBlocked(name string, root rex.Record) error {
	return &Error{Code: ExitBusy, Err: fmt.Errorf("park: %s is blocked: %s", name, strings.TrimSpace(root.Kind+" "+root.Msg))}
}

func (s *Service) rootOf(ctx context.Context, target rex.Target, blockID string) (rex.Record, bool, error) {
	statuses, err := s.client.ProgramStatus(ctx, target, blockID)
	if err != nil {
		return rex.Record{}, false, classifyStep("status", err)
	}
	root, ok := rex.Root(statuses)
	return root, ok, nil
}

func (s *Service) writeRequest(ctx context.Context, target rex.Target, ws, name string, watch []string, prompt string) error {
	args := append([]string{ws, name}, watch...)
	err := s.client.RunScript(ctx, target, ParkScript, append(args, prompt))
	if err == nil {
		return nil
	}
	if exitStatus(err, exitParkWrite) {
		return &Error{Code: ExitRex, Err: fmt.Errorf("park: could not write the request on the host; nothing was typed into %s", name)}
	}
	return classifyStep("park", err)
}

func (s *Service) withdraw(ctx context.Context, target rex.Target, ws, name string, cause error) error {
	note := "the request was removed"
	if err := s.client.RunScript(context.WithoutCancel(ctx), target, parkRemoveScript, []string{ws, name}); err != nil {
		note = "the request file on the host could not be removed: " + err.Error()
	}
	return &Error{Code: codeOf(cause), Err: fmt.Errorf("%w; %s", cause, note)}
}

func (s *Service) typeExit(ctx context.Context, target rex.Target, blockID, name string) error {
	if err := s.client.Send(ctx, target, blockID, "/exit"); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("park: could not type /exit into %s: %w", name, err)}
	}
	if err := s.client.SendKey(ctx, target, blockID, "enter"); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("park: /exit is typed in %s's input box but not submitted (the next Enter would end it unparked: run agent stop to clear the box): %w", name, err)}
	}
	return nil
}

func (s *Service) awaitExit(ctx context.Context, target rex.Target, blockID, name string) error {
	waitCtx, cancel := context.WithTimeout(ctx, s.limit)
	defer cancel()
	interval := pollInterval(s.limit)
	for {
		root, ok, err := s.rootOf(waitCtx, target, blockID)
		if err == nil && !ok {
			return nil
		}
		if err == nil && root.State != "blocked" {
			err = s.confirmExit(waitCtx, target, blockID, name)
		}
		if err == nil {
			err = sleepFor(waitCtx, interval)
		}
		if err != nil {
			return s.waitFailed(ctx, waitCtx, name, err)
		}
	}
}

func (s *Service) confirmExit(ctx context.Context, target rex.Target, blockID, name string) error {
	screen, err := s.client.Capture(ctx, target, blockID)
	if err != nil {
		return classifyStep("capture", err)
	}
	if !showsExitDialog(screen) {
		return nil
	}
	if err := s.client.SendKey(ctx, target, blockID, "enter"); err != nil {
		return &Error{Code: ExitRex, Err: fmt.Errorf("park: %s shows the exit confirmation but Enter could not be sent; the request is kept; run agent stop to cancel: %w", name, err)}
	}
	return nil
}

const (
	exitDialog        = "Exit and stop tasks"
	exitDialogStay    = "Stay"
	exitDialogConfirm = "Enter to confirm"
	exitDialogLines   = 12
)

func showsExitDialog(screen string) bool {
	var tail []string
	for _, line := range strings.Split(screen, "\n") {
		if strings.TrimSpace(line) != "" {
			tail = append(tail, line)
		}
	}
	tail = tail[max(0, len(tail)-exitDialogLines):]
	text := strings.Join(tail, "\n")
	return strings.Contains(text, exitDialog) && (strings.Contains(text, exitDialogStay) || strings.Contains(text, exitDialogConfirm))
}

func (s *Service) waitFailed(parent, waitCtx context.Context, name string, err error) error {
	if parent.Err() == nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
		return &Error{Code: ExitRex, Err: fmt.Errorf("park: typed /exit but %s is still running after %s; /exit may still end it; the request is kept, so it parks when claude ends; run agent stop to cancel", name, s.limit)}
	}
	var wsErr *Error
	if errors.As(err, &wsErr) {
		return err
	}
	return classifyStep("park", err)
}

func sleepFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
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
			why := "already has a pane; if agent ls shows it unknown after a Rex restart, run:"
			if parked {
				why = "is parked; to wake it early run:"
			}
			return "", &Error{Code: ExitExists, Err: fmt.Errorf("panes: %s %s %s", name, why, RecoveryCommand(server != "", ws, name))}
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
