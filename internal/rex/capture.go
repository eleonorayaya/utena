package rex

import (
	"context"
	"encoding/json"
	"fmt"
)

type runWire struct {
	WindowID string   `json:"window_id"`
	BlockIDs []string `json:"block_ids"`
}

func (c *Client) RunKeepOpen(ctx context.Context, t Target, script string, scriptArgs []string) (string, error) {
	args := append(t.args("run"), "--focus=false", "--keep-open", "--shell=none", "--json", "--", "sh", "-c", script, "sh")
	out, err := c.runner.Run(ctx, append(args, scriptArgs...))
	if err != nil {
		return "", err
	}
	var wire runWire
	if err := json.Unmarshal(out, &wire); err != nil {
		return "", fmt.Errorf("read run output: %w: %v", ErrReply, err)
	}
	if len(wire.BlockIDs) != 1 || wire.BlockIDs[0] == "" {
		return "", fmt.Errorf("read run output: %w: want one block id, got %d", ErrReply, len(wire.BlockIDs))
	}
	return wire.BlockIDs[0], nil
}

func (c *Client) Wait(ctx context.Context, t Target, block string) error {
	_, err := c.runner.Run(ctx, append(t.args("wait"), block))
	return err
}

func (c *Client) CaptureVT(ctx context.Context, t Target, block string) (string, error) {
	out, err := c.runner.Run(ctx, append(t.args("capture"), "-b", block, "--trim", "--format=vt"))
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (c *Client) Capture(ctx context.Context, t Target, block string) (string, error) {
	out, err := c.runner.Run(ctx, append(t.args("capture"), "-b", block, "--trim", "--unwrap"))
	if err != nil {
		return "", err
	}
	return string(out), nil
}
