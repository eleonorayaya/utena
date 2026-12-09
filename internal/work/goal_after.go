package work

import (
	"context"
	"fmt"
	"strings"
)

// GoalWait says why a task cannot start because its goal waits for other work,
// or "" when the goal has nothing open to wait for.
func (c *Client) GoalWait(ctx context.Context, who string, it Item) (string, error) {
	if it.Type != taskType || it.Parent == "" {
		return "", nil
	}
	goal, err := c.Show(ctx, who, it.Parent)
	if err != nil {
		return "", err
	}
	if goal.Type != goalType {
		return "", nil
	}
	for _, d := range goal.Dependencies {
		if d.Type == "blocks" && d.Status != statusDone {
			return fmt.Sprintf("its goal %s waits for %s (%s)", goal.ID, d.ID, d.Status), nil
		}
	}
	return "", nil
}

// refuseOwnTree refuses a goal waiting on itself or on anything under itself:
// its tasks could never start.
func refuseOwnTree(it Item, deps []string) error {
	if it.Type != goalType {
		return nil
	}
	for _, dep := range deps {
		if dep == it.ID || strings.HasPrefix(dep, it.ID+".") {
			return &RuleError{Msg: fmt.Sprintf("goal %s cannot wait for %s: its tasks could never start", it.ID, dep)}
		}
	}
	return nil
}
