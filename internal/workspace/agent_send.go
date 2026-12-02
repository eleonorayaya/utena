package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	ExitBusy         = 1
	ExitBlocked      = 6
	ExitFailed       = 7
	ExitCannotFollow = 8
)

// Turn is the pane's root record that ended a turn.
type Turn struct {
	State string
	Kind  string
	Msg   string
}

// ExitCode is the exit code for the state the turn ended in.
func (t Turn) ExitCode() int {
	switch t.State {
	case "blocked":
		return ExitBlocked
	case "error":
		return ExitFailed
	}
	return ExitDone
}

// Lines is what the command prints: the state, then kind and msg when set.
func (t Turn) Lines() []string {
	lines := []string{t.State}
	if t.State == "blocked" && t.Kind != "" {
		lines = append(lines, "kind: "+t.Kind)
	}
	if (t.State == "blocked" || t.State == "error") && t.Msg != "" {
		lines = append(lines, "msg: "+t.Msg)
	}
	return lines
}

type agentPane struct {
	target rex.Target
	id     string
	stream *rex.Stream
	root   rex.Record
}

// SendAgent types prompt into agent name and returns when its turn ends.
func (s *Service) SendAgent(ctx context.Context, server, ws, name, prompt string) (Turn, error) {
	if prompt == "" {
		return Turn{}, usageError("PROMPT must not be empty")
	}
	return s.followAgent(ctx, server, ws, name, "send", prompt, true)
}

// WaitAgent returns when the agent's running turn ends, or at once when none is running.
func (s *Service) WaitAgent(ctx context.Context, server, ws, name string) (Turn, error) {
	return s.followAgent(ctx, server, ws, name, "wait", "", false)
}

func (s *Service) followAgent(ctx context.Context, server, ws, name, step, prompt string, send bool) (Turn, error) {
	if !namePattern.MatchString(ws) {
		return Turn{}, usageError("WS %q must match %s", ws, namePattern)
	}
	if !namePattern.MatchString(name) {
		return Turn{}, usageError("NAME %q must match %s", name, namePattern)
	}
	target := rex.Target{Session: ws, Server: server}

	sessions, err := s.client.ListSessions(ctx, rex.Target{Server: server})
	if err != nil {
		return Turn{}, classifyStep("list", err)
	}
	if !hasSession(sessions, ws) {
		return Turn{}, &Error{Code: ExitNoHost, Err: fmt.Errorf("list: workspace %s is not running", ws)}
	}
	blocks, err := s.client.ListBlocks(ctx, target)
	if err != nil {
		return Turn{}, classifyStep("panes", err)
	}
	var ids []string
	for _, block := range blocks {
		if block.Label == name {
			ids = append(ids, block.BlockID)
		}
	}
	switch len(ids) {
	case 0:
		return Turn{}, &Error{Code: ExitNoHost, Err: fmt.Errorf("panes: no agent %s", name)}
	case 1:
	default:
		return Turn{}, &Error{Code: ExitCannotFollow, Err: fmt.Errorf("panes: %s is ambiguous", name)}
	}
	id := ids[0]

	stream, err := s.client.Subscribe(ctx, target)
	if err != nil {
		return Turn{}, classifyStep(step, err)
	}
	defer stream.Close()
	if err := waitLive(ctx, stream); err != nil {
		return Turn{}, err
	}
	stream.Discard()

	records, err := s.client.ProgramStatus(ctx, target, id)
	if err != nil {
		return Turn{}, classifyStep("status", err)
	}
	root, ok := rex.Root(records)
	if !ok {
		return Turn{}, &Error{Code: ExitCannotFollow, Err: fmt.Errorf("status: %s reports no status; send/wait can't tell when its turn ends", name)}
	}
	pane := agentPane{target: target, id: id, stream: stream, root: root}
	if send {
		return s.sendTurn(ctx, pane, name, prompt)
	}
	if root.State != "working" {
		return turnOf(root)
	}
	record, err := followTurn(ctx, pane, false)
	if err != nil {
		return Turn{}, err
	}
	return turnOf(record)
}

func (s *Service) sendTurn(ctx context.Context, pane agentPane, name, prompt string) (Turn, error) {
	switch pane.root.State {
	case "working":
		return Turn{}, &Error{Code: ExitBusy, Err: fmt.Errorf("send: %s is working", name)}
	case "blocked":
		detail := strings.TrimSpace(pane.root.Kind + " " + pane.root.Msg)
		return Turn{}, &Error{Code: ExitBusy, Err: fmt.Errorf("send: %s is blocked: %s", name, detail)}
	}
	if err := s.client.Send(ctx, pane.target, pane.id, prompt); err != nil {
		return Turn{}, classifyStep("send", err)
	}
	if err := s.client.SendKey(ctx, pane.target, pane.id, "enter"); err != nil {
		stepErr := classifyStep("send", err).(*Error)
		return Turn{}, &Error{Code: stepErr.Code, Err: fmt.Errorf("send: the text is typed but not submitted: %w", err)}
	}
	record, err := followTurn(ctx, pane, true)
	if err != nil {
		return Turn{}, err
	}
	return turnOf(record)
}

func turnOf(record rex.Record) (Turn, error) {
	switch record.State {
	case "idle", "done", "blocked", "error":
		return Turn{State: record.State, Kind: record.Kind, Msg: record.Msg}, nil
	}
	return Turn{}, &Error{Code: ExitRex, Err: fmt.Errorf("status: unexpected agent state %q", record.State)}
}

func waitLive(ctx context.Context, stream *rex.Stream) error {
	for {
		event, err := stream.Next(ctx)
		if err != nil {
			return streamError(err)
		}
		if event.Kind == rex.KindClientConnected && event.ClientPID == stream.PID() {
			return nil
		}
	}
}

// followTurn reads events until the pane's root record leaves working. With
// needWorking, a record before the first working one doesn't count.
func followTurn(ctx context.Context, pane agentPane, needWorking bool) (rex.Record, error) {
	started := !needWorking
	for {
		event, err := pane.stream.Next(ctx)
		if err != nil {
			return rex.Record{}, streamError(err)
		}
		if event.BlockID != pane.id {
			continue
		}
		switch event.Kind {
		case rex.KindBlockClosed, rex.KindChildExited:
			return rex.Record{}, &Error{Code: ExitNoHost, Err: errors.New("follow events: the pane closed or its program exited")}
		case rex.KindStatusChanged:
			if !rex.IsRoot(event.StatusID) {
				continue
			}
			if event.State == "working" {
				started = true
				continue
			}
			if started {
				return rex.Record{State: event.State, Kind: event.StatusKind, Msg: event.Msg}, nil
			}
		}
	}
}

func streamError(err error) error {
	if errors.Is(err, io.EOF) {
		return &Error{Code: ExitRex, Err: errors.New("follow events: the event stream ended")}
	}
	return classifyStep("follow events", err)
}
