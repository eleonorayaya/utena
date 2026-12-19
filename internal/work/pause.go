package work

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/api"
)

// PauseKind is the await kind of a pause gate: a wait a person puts on any item by hand. Only
// the REST composition writes it; real bd's command line does not know it.
const PauseKind = api.AwaitPause

// pauseGates is the open pause gates the item waits on.
func (c *Client) pauseGates(ctx context.Context, who string, it Item) ([]Item, error) {
	open, err := c.OpenItems(ctx, who, it.After())
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, g := range open {
		if g.AwaitType == PauseKind {
			out = append(out, g)
		}
	}
	return out, nil
}

// Pause makes a pause gate that blocks a task or a goal and returns its id. An item holds at
// most one open pause, so a resume has one thing to undo.
func (c *Client) Pause(ctx context.Context, who, id, text string) (string, error) {
	if err := ValidateID(id); err != nil {
		return "", err
	}
	if err := ValidateText("TEXT", text); err != nil {
		return "", err
	}
	it, err := c.Show(ctx, who, id)
	if err != nil {
		return "", err
	}
	if it.Type == gateType {
		return "", invalid("%s is a wait: close it to end it", id)
	}
	if it.Status == statusDone {
		return "", &RuleError{Msg: id + " is closed"}
	}
	gates, err := c.pauseGates(ctx, who, it)
	if err != nil {
		return "", err
	}
	if len(gates) > 0 {
		return "", &RuleError{Msg: fmt.Sprintf("%s is already paused (%s)", id, gates[0].ID)}
	}
	out, err := c.write(ctx, who, "gate", "create", "--type", PauseKind, "--blocks", id, "--title="+text, "--json")
	if err != nil {
		return "", fmt.Errorf("pause %s: %w", id, err)
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &made); err != nil || !idPattern.MatchString(made.ID) {
		return "", errors.New("bd printed output that is not a gate")
	}
	return made.ID, nil
}

// Resume closes the open pause gates of an item.
func (c *Client) Resume(ctx context.Context, who, id, reason string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if reason != "" {
		if err := ValidateText("REASON", reason); err != nil {
			return err
		}
	}
	it, err := c.Show(ctx, who, id)
	if err != nil {
		return err
	}
	gates, err := c.pauseGates(ctx, who, it)
	if err != nil {
		return err
	}
	if len(gates) == 0 {
		return &RuleError{Msg: id + " is not paused"}
	}
	for _, g := range gates {
		args := []string{"close", g.ID}
		if reason != "" {
			args = append(args, "--reason="+reason)
		}
		if _, err := c.write(ctx, who, args...); err != nil {
			return fmt.Errorf("resume %s: %w", id, err)
		}
	}
	return nil
}
