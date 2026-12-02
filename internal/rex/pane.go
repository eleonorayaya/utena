package rex

import (
	"context"
	"encoding/json"
	"fmt"
)

func (c *Client) CloseBlock(ctx context.Context, t Target, block string) error {
	_, err := c.runner.Run(ctx, append(t.args("block", "close"), block))
	return err
}

func (c *Client) RunPane(ctx context.Context, t Target, label, script string, scriptArgs []string) (string, error) {
	args := append(t.args("run"), "--label", label, "--focus=false", "--json", "--", "sh", "-c", script, "sh")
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
