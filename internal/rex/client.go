package rex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

type Target struct {
	Session string
	Server  string
}

type Block struct {
	BlockID   string
	SessionID string
}

type Client struct {
	runner Runner
}

func NewClient(runner Runner) *Client {
	return &Client{runner: runner}
}

func (t Target) base() []string {
	args := []string{"--autostart=false"}
	if t.Server != "" {
		args = append(args, "-S", t.Server)
	}
	return args
}

func (t Target) args(command ...string) []string {
	args := append(t.base(), command...)
	if t.Session != "" {
		args = append(args, "-s", t.Session)
	}
	return args
}

type inspectWire struct {
	SessionID string `json:"session_id"`
	Block     struct {
		BlockID string `json:"block_id"`
	} `json:"block"`
}

func (c *Client) InspectBlock(ctx context.Context, t Target, pane string) (Block, error) {
	args := append(t.args("block", "inspect"), "--json", "--", pane)
	out, err := c.runner.Run(ctx, args)
	if err != nil {
		return Block{}, err
	}
	var wire inspectWire
	if err := json.Unmarshal(out, &wire); err != nil {
		return Block{}, fmt.Errorf("read block inspect output: %w", err)
	}
	if wire.Block.BlockID == "" || wire.SessionID == "" {
		return Block{}, fmt.Errorf("read block inspect output: no block id or session id")
	}
	return Block{BlockID: wire.Block.BlockID, SessionID: wire.SessionID}, nil
}

func (c *Client) RunScript(ctx context.Context, t Target, script string, scriptArgs []string) error {
	args := append(t.args("run"), "--wait", "--focus=false", "--", "sh", "-c", script, "sh")
	args = append(args, scriptArgs...)
	_, err := c.runner.Run(ctx, args)
	return err
}

func (c *Client) InstallHost(ctx context.Context, endpoint, label string, yes bool, stdin io.Reader, stdout, stderr io.Writer) error {
	args := []string{"--autostart=false", "server", "install", "--label", label}
	if yes {
		args = append(args, "--yes")
	}
	args = append(args, endpoint)
	return c.runner.RunInteractive(ctx, args, stdin, stdout, stderr)
}

func (c *Client) Probe(ctx context.Context, endpoint string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, err := c.runner.Run(ctx, []string{"--autostart=false", "-S", endpoint, "--timeout", timeout.String(), "server", "status", "--json"})
	return err
}

func (c *Client) Copy(ctx context.Context, server string, sources []string, dest string) error {
	args := append(Target{Server: server}.base(), "cp", "-r", "--")
	args = append(args, sources...)
	args = append(args, dest)
	_, err := c.runner.Run(ctx, args)
	return err
}

func (c *Client) Send(ctx context.Context, t Target, pane, text string) error {
	args := append(t.args("send"), "-b", pane, "--", text)
	_, err := c.runner.Run(ctx, args)
	return err
}

func (c *Client) SendKey(ctx context.Context, t Target, pane, key string) error {
	args := append(t.args("send-key"), "-b", pane, key)
	_, err := c.runner.Run(ctx, args)
	return err
}

func (c *Client) Subscribe(ctx context.Context, t Target) (*Stream, error) {
	args := append(t.args("events"), "--json")
	process, err := c.runner.Start(ctx, args)
	if err != nil {
		return nil, err
	}
	return &Stream{process: process}, nil
}
