package work

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

const (
	TagReadyToMerge = "ready-to-merge"
	TagStuck        = "stuck"
)

func (i Item) HasTag(tag string) bool { return slices.Contains(i.Labels, tag) }

func (c *Client) listBrief(ctx context.Context, what string, args ...string) ([]Item, error) {
	out, err := c.read(ctx, actor, append([]string{"list"}, append(args, "--json", "--limit", "0", "--brief")...)...)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", what, err)
	}
	items, err := c.parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", what, err)
	}
	return items, nil
}

func (c *Client) InProgressAll(ctx context.Context) ([]Item, error) {
	return c.listBrief(ctx, "the tasks in progress", "--status", "in_progress")
}

// OpenAll lists the items that are not closed, as bd stores them (no name is read as another).
func (c *Client) OpenAll(ctx context.Context) ([]Item, error) {
	return c.listBrief(ctx, "the open items", "--status", "open,in_progress,blocked,deferred,pinned,hooked")
}

// OpenFull lists the items that are not closed with their labels and creators, for the grant report.
func (c *Client) OpenFull(ctx context.Context) ([]Item, error) {
	out, err := c.read(ctx, actor, "list", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--json", "--limit", "0")
	if err != nil {
		return nil, fmt.Errorf("list the open items: %w", err)
	}
	items, err := c.parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("list the open items: %w", err)
	}
	return items, nil
}

// ReadyTasks lists the tasks bd counts as ready (open, nothing they wait for still open), as work ls
// --state ready reads them: bd list --json gives a dependency without its status.
func (c *Client) ReadyTasks(ctx context.Context) ([]Item, error) {
	out, err := c.read(ctx, actor, "ready", "-t", taskType, "--json", "--limit", "0", "--brief")
	if err != nil {
		return nil, fmt.Errorf("list the ready tasks: %w", err)
	}
	items, err := c.parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("list the ready tasks: %w", err)
	}
	return items, nil
}

// ReplaceLabel swaps one label of an item for another, adding the new one first so that no
// moment leaves the item without it.
func (c *Client) ReplaceLabel(ctx context.Context, id, from, to string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if _, err := c.write(ctx, actor, "label", "add", id, to); err != nil {
		return fmt.Errorf("label %s: %w", id, err)
	}
	if _, err := c.write(ctx, actor, "label", "remove", id, from); err != nil {
		return fmt.Errorf("label %s: %w", id, err)
	}
	return nil
}

func (c *Client) HeldBy(ctx context.Context, assignee string) ([]Item, error) {
	if assignee == "" || strings.HasPrefix(assignee, "-") || strings.ContainsAny(assignee, " \t\r\n") {
		return nil, invalid("the assignee %q is not a valid actor", assignee)
	}
	items, err := c.listBrief(ctx, "the tasks held by "+assignee, "--status", "in_progress", "--assignee", assignee)
	if err != nil || assignee != c.alias || c.alias == "" {
		return items, err
	}
	stored, err := c.listBrief(ctx, "the tasks held by "+actor, "--status", "in_progress", "--assignee", actor)
	return mergeByID(items, stored), err
}

// mergeByID is first followed by the items of more that first does not have.
func mergeByID(first, more []Item) []Item {
	seen := make(map[string]bool, len(first))
	for _, it := range first {
		seen[it.ID] = true
	}
	for _, it := range more {
		if !seen[it.ID] {
			first = append(first, it)
		}
	}
	return first
}

func (c *Client) ReadyToMerge(ctx context.Context) ([]Item, error) {
	return c.listBrief(ctx, "the tasks ready to merge", "-l", TagReadyToMerge)
}

func (c *Client) MarkStuck(ctx context.Context, id, text string) error {
	if err := c.Tag(ctx, actor, id, []string{TagStuck}, false); err != nil {
		return err
	}
	return c.Note(ctx, actor, id, text)
}

func (c *Client) Release(ctx context.Context, it Item) error {
	if it.Assignee == "" {
		return invalid("%s is not held by anyone", it.ID)
	}
	if it.Marked() {
		return MarkedRelease(it.ID)
	}
	if err := c.Unclaim(ctx, it.Holder(), it.ID); err != nil {
		return err
	}
	if it.HasTag(TagStuck) {
		return c.Tag(ctx, actor, it.ID, []string{TagStuck}, true)
	}
	return nil
}
