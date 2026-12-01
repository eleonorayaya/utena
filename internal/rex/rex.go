package rex

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const TerminalCreator = "com.superlogical.terminal"

var ErrStreamEnded = errors.New("event stream ended")

type Target struct {
	Server  string
	Timeout string
	Session string
	Block   string
}

type Pane struct {
	SessionID string
	BlockID   string
}

type Block struct {
	ID      string
	Label   string
	Creator string
}

type Record struct {
	ID        string
	State     string
	Kind      string
	Msg       string
	UpdatedAt time.Time
}

type ResumeRecord struct {
	Program string
	Chosen  bool
	Command []string
}

type EventType string

const (
	StatusChanged    EventType = "program_status_changed"
	StatusRemoved    EventType = "program_status_removed"
	BlockClosed      EventType = "block_closed"
	SessionDestroyed EventType = "session_destroyed"
	StreamEnded      EventType = "stream_ended"
)

type Event struct {
	Type       EventType
	SessionID  string
	BlockID    string
	Record     Record
	RemovedIDs []string
	Reason     string
	Err        error
}

type Client interface {
	Pane(ctx context.Context, t Target) (Pane, error)
	Blocks(ctx context.Context, t Target) ([]Block, error)
	ProgramStatus(ctx context.Context, t Target) ([]Record, error)
	ResumeRecords(ctx context.Context, t Target) ([]ResumeRecord, error)
	Watch(ctx context.Context, t Target) (<-chan Event, error)
	Send(ctx context.Context, t Target, text string) error
	SendKey(ctx context.Context, t Target, key string) error
}

type ExitError struct {
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	if e.Stderr != "" {
		return e.Stderr
	}
	return fmt.Sprintf("rex exited with status %d", e.Code)
}
