package rex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

type CLI struct {
	path string
}

var _ Client = (*CLI)(nil)

func NewCLI(path string) *CLI {
	return &CLI{path: path}
}

func (c *CLI) Pane(ctx context.Context, t Target) (Pane, error) {
	args := []string{"block", "inspect", "--json"}
	if t.Session != "" {
		args = append(args, "-s", t.Session)
	}
	if t.Block != "" {
		args = append(args, "--", t.Block)
	}
	out, err := c.output(ctx, t, nil, args...)
	if err != nil {
		return Pane{}, err
	}
	var v struct {
		SessionID string `json:"session_id"`
		Block     struct {
			BlockID string `json:"block_id"`
		} `json:"block"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return Pane{}, fmt.Errorf("decode block inspect: %w", err)
	}
	return Pane{SessionID: v.SessionID, BlockID: v.Block.BlockID}, nil
}

func (c *CLI) Blocks(ctx context.Context, t Target) ([]Block, error) {
	args := []string{"block", "ls", "--json"}
	if t.Session != "" {
		args = append(args, "-s", t.Session)
	}
	out, err := c.output(ctx, t, nil, args...)
	if err != nil {
		return nil, err
	}
	var v struct {
		Blocks []struct {
			BlockID     string `json:"block_id"`
			Label       string `json:"label"`
			CreatorName string `json:"creator_name"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("decode block ls: %w", err)
	}
	blocks := make([]Block, 0, len(v.Blocks))
	for _, b := range v.Blocks {
		blocks = append(blocks, Block{ID: b.BlockID, Label: b.Label, Creator: b.CreatorName})
	}
	return blocks, nil
}

func (c *CLI) ProgramStatus(ctx context.Context, t Target) ([]Record, error) {
	args := append([]string{"block", "call"}, scope(t)...)
	out, err := c.output(ctx, t, nil, append(args, "program_status")...)
	if err != nil {
		return nil, err
	}
	var v struct {
		Records []wireRecord `json:"records"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("decode program status: %w", err)
	}
	records := make([]Record, 0, len(v.Records))
	for _, r := range v.Records {
		records = append(records, r.record())
	}
	return records, nil
}

func (c *CLI) ResumeRecords(ctx context.Context, t Target) ([]ResumeRecord, error) {
	args := append([]string{"block", "call"}, scope(t)...)
	out, err := c.output(ctx, t, nil, append(args, "program_resume_records")...)
	if err != nil {
		return nil, err
	}
	var v struct {
		Records []struct {
			Program string   `json:"program"`
			Chosen  bool     `json:"chosen"`
			Command []string `json:"command"`
		} `json:"records"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("decode program resume records: %w", err)
	}
	records := make([]ResumeRecord, 0, len(v.Records))
	for _, r := range v.Records {
		records = append(records, ResumeRecord{Program: r.Program, Chosen: r.Chosen, Command: r.Command})
	}
	return records, nil
}

func (c *CLI) Send(ctx context.Context, t Target, text string) error {
	_, err := c.output(ctx, t, strings.NewReader(text), append([]string{"send"}, scope(t)...)...)
	return err
}

func (c *CLI) SendKey(ctx context.Context, t Target, key string) error {
	args := append([]string{"send-key"}, scope(t)...)
	_, err := c.output(ctx, t, nil, append(args, "--", key)...)
	return err
}

func (c *CLI) Watch(ctx context.Context, t Target) (<-chan Event, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := c.command(ctx, t, "events", "-s", t.Session, "--json")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("open rex events output: %w", err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start rex events: %w", err)
	}
	lines := bufio.NewScanner(stdout)
	lines.Buffer(make([]byte, 64*1024), 16*1024*1024)
	if !lines.Scan() {
		err := cmd.Wait()
		cancel()
		return nil, streamError(err, &stderr)
	}
	first := bytes.Clone(lines.Bytes())
	events := make(chan Event)
	go func() {
		defer close(events)
		defer cancel()
		deliver := func(line []byte) {
			if ev, ok := parseEvent(line); ok {
				select {
				case events <- ev:
				case <-ctx.Done():
				}
			}
		}
		deliver(first)
		for lines.Scan() {
			deliver(lines.Bytes())
		}
		err := cmd.Wait()
		if ctx.Err() != nil {
			return
		}
		select {
		case events <- Event{Type: StreamEnded, Err: streamError(err, &stderr)}:
		case <-ctx.Done():
		}
	}()
	return events, nil
}

func (c *CLI) command(ctx context.Context, t Target, args ...string) *exec.Cmd {
	full := []string{"--autostart=false"}
	if t.Server != "" {
		full = append(full, "-S", t.Server)
	}
	if t.Timeout != "" {
		full = append(full, "--timeout", t.Timeout)
	}
	cmd := exec.CommandContext(ctx, c.path, append(full, args...)...)
	cmd.WaitDelay = time.Second
	return cmd
}

func (c *CLI) output(ctx context.Context, t Target, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := c.command(ctx, t, args...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, exitError(err, &stderr)
	}
	return out, nil
}

func scope(t Target) []string {
	var args []string
	if t.Session != "" {
		args = append(args, "-s", t.Session)
	}
	if t.Block != "" {
		args = append(args, "-b", t.Block)
	}
	return args
}

func exitError(err error, stderr *bytes.Buffer) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		msg := strings.TrimPrefix(strings.TrimSpace(stderr.String()), "Error: ")
		return &ExitError{Code: ee.ExitCode(), Stderr: msg}
	}
	return fmt.Errorf("run rex: %w", err)
}

func streamError(err error, stderr *bytes.Buffer) error {
	if err == nil {
		return ErrStreamEnded
	}
	return exitError(err, stderr)
}

type wireRecord struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	Kind      string    `json:"kind"`
	Msg       string    `json:"msg"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (w wireRecord) record() Record {
	return Record(w)
}

type wireEvent struct {
	Type    string `json:"type"`
	Payload struct {
		SessionID string `json:"session_id"`
		Event     struct {
			Type    string `json:"type"`
			Payload struct {
				BlockID string          `json:"block_id"`
				Name    string          `json:"name"`
				Payload json.RawMessage `json:"payload"`
			} `json:"payload"`
		} `json:"event"`
	} `json:"payload"`
}

func parseEvent(line []byte) (Event, bool) {
	var w wireEvent
	if err := json.Unmarshal(line, &w); err != nil {
		return Event{}, false
	}
	switch w.Type {
	case "session_destroyed":
		return Event{Type: SessionDestroyed, SessionID: w.Payload.SessionID}, true
	case "session_event":
	default:
		return Event{}, false
	}
	inner := w.Payload.Event
	ev := Event{SessionID: w.Payload.SessionID, BlockID: inner.Payload.BlockID}
	switch inner.Type {
	case "block_closed":
		ev.Type = BlockClosed
		return ev, true
	case "block_event":
	default:
		return Event{}, false
	}
	switch inner.Payload.Name {
	case "program_status_changed":
		var p struct {
			ID     string     `json:"id"`
			Record wireRecord `json:"record"`
		}
		if err := json.Unmarshal(inner.Payload.Payload, &p); err != nil {
			return Event{}, false
		}
		ev.Type = StatusChanged
		ev.Record = p.Record.record()
		ev.Record.ID = p.ID
	case "program_status_removed":
		var p struct {
			IDs    []string `json:"ids"`
			Reason string   `json:"reason"`
		}
		if err := json.Unmarshal(inner.Payload.Payload, &p); err != nil {
			return Event{}, false
		}
		ev.Type = StatusRemoved
		ev.RemovedIDs = p.IDs
		ev.Reason = p.Reason
	default:
		return Event{}, false
	}
	return ev, true
}
