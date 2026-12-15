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

// ChildPID is the pid of the program the pane started, 0 when it has exited (Rex's `process` block method).
func (c *Client) ChildPID(ctx context.Context, t Target, block string) (int, error) {
	out, err := c.runner.Run(ctx, append(t.args("block", "call"), "-b", block, "process"))
	if err != nil {
		return 0, err
	}
	var wire struct {
		Child *struct {
			PID int `json:"pid"`
		} `json:"child"`
	}
	if err := json.Unmarshal(out, &wire); err != nil {
		return 0, fmt.Errorf("read process output: %w", err)
	}
	if wire.Child == nil {
		return 0, nil
	}
	return wire.Child.PID, nil
}

func (c *Client) RenameWindow(ctx context.Context, t Target, window, label string) error {
	_, err := c.runner.Run(ctx, append(t.args("window", "rename"), window, label))
	return err
}

func (c *Client) RunPane(ctx context.Context, t Target, label, script string, scriptArgs []string) (string, error) {
	id, _, err := c.RunPaneWindow(ctx, t, label, script, scriptArgs)
	return id, err
}

// RunPaneWindow is RunPane that also returns the ID of the window (tab) Rex put the pane in.
func (c *Client) RunPaneWindow(ctx context.Context, t Target, label, script string, scriptArgs []string) (string, string, error) {
	args := append(t.args("run"), "--label", label, "--focus=false", "--json", "--", "sh", "-c", script, "sh")
	out, err := c.runner.Run(ctx, append(args, scriptArgs...))
	if err != nil {
		return "", "", err
	}
	var wire runWire
	if err := json.Unmarshal(out, &wire); err != nil {
		return "", "", fmt.Errorf("read run output: %w: %v", ErrReply, err)
	}
	if len(wire.BlockIDs) != 1 || wire.BlockIDs[0] == "" {
		return "", "", fmt.Errorf("read run output: %w: want one block id, got %d", ErrReply, len(wire.BlockIDs))
	}
	return wire.BlockIDs[0], wire.WindowID, nil
}
