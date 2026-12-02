package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

var ErrReply = errors.New("unreadable reply")

type Session struct {
	SessionID string
	Label     string
}

type listWire struct {
	Sessions *[]struct {
		SessionID string `json:"session_id"`
		Label     string `json:"label"`
	} `json:"sessions"`
}

type newWire struct {
	SessionID string `json:"session_id"`
}

func (c *Client) ListSessions(ctx context.Context, t Target) ([]Session, error) {
	out, err := c.runner.Run(ctx, append(t.base(), "ls", "--json"))
	if err != nil {
		return nil, err
	}
	var wire listWire
	if err := json.Unmarshal(out, &wire); err != nil {
		return nil, fmt.Errorf("read ls output: %w: %v", ErrReply, err)
	}
	if wire.Sessions == nil {
		return nil, fmt.Errorf("read ls output: %w: no sessions", ErrReply)
	}
	sessions := make([]Session, 0, len(*wire.Sessions))
	for _, s := range *wire.Sessions {
		sessions = append(sessions, Session{SessionID: s.SessionID, Label: s.Label})
	}
	return sessions, nil
}

func (c *Client) NewSession(ctx context.Context, t Target, label, script string, scriptArgs []string) (string, error) {
	args := append(t.base(), "new", label, "--json", "--", "sh", "-c", script, "sh")
	out, err := c.runner.Run(ctx, append(args, scriptArgs...))
	if err != nil {
		return "", err
	}
	return readSessionID(out)
}

func readSessionID(out []byte) (string, error) {
	var wire newWire
	if err := json.Unmarshal(out, &wire); err != nil {
		return "", fmt.Errorf("read new output: %w: %v", ErrReply, err)
	}
	if wire.SessionID == "" {
		return "", fmt.Errorf("read new output: %w: no session id", ErrReply)
	}
	return wire.SessionID, nil
}

func (c *Client) NewPlainSession(ctx context.Context, t Target, label string) (string, error) {
	out, err := c.runner.Run(ctx, append(t.base(), "new", label, "--json"))
	if err != nil {
		return "", err
	}
	return readSessionID(out)
}

func (c *Client) KillSession(ctx context.Context, t Target, session string) error {
	_, err := c.runner.Run(ctx, append(t.base(), "kill", session))
	return err
}
