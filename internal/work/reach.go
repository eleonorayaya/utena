package work

import (
	"context"
	"fmt"
	"slices"

	"github.com/eleonorayaya/utena/internal/api"
)

// isReach says whether it is held by who or awaits the approval of who (its approver label, W5): the tasks an agent
// caller reaches whatever goal they belong to (G7).
func isReach(it Item, who string) bool {
	if who == "" {
		return false
	}
	if it.Assignee == who {
		return true
	}
	a, ok := it.ApproverLabel()
	return ok && a == who
}

// HasReach says whether any open item is held by who or awaits its approval: an agent whose workspace has no goals is
// told so only when this is false.
func (c *Client) HasReach(ctx context.Context, who string) (bool, error) {
	for _, args := range [][]string{
		{"list", "--json", "--limit", "1", "--assignee", who},
		{"list", "--json", "--limit", "1", "-l", api.ApproverLabelPrefix + who},
	} {
		items, err := c.readItems(ctx, who, "list the work reached by "+who, args)
		if err != nil {
			return false, err
		}
		if len(items) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// reachItems are the items held by o.Actor or awaiting its approval that the form of o keeps, in any goal.
func (c *Client) reachItems(ctx context.Context, who string, o ScopedOptions) ([]Item, error) {
	labels, err := tagLabels(o.Tags)
	if err != nil {
		return nil, err
	}
	if o.Project != "" {
		l, err := label(o.Project)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		labels = append(labels, "-l", l)
	}
	var reads [][]string
	switch o.Kind {
	case ListReady:
		// A ready task is open and not marked, so only an assignee can hold one.
		reads = append(reads, []string{"ready", "--assignee", o.Actor, "-t", taskType, "--json", "--limit", fmt.Sprint(ListLimit)})
	case ListBlocked:
		reads = append(reads, []string{"blocked", "--json"})
	default:
		base := []string{"list", "--json", "--limit", "0"}
		if o.All {
			base = append(base, "--all")
		}
		for _, fl := range filterLabels(o.Approver, o.Done) {
			base = append(base, "-l", fl)
		}
		reads = append(reads, append(slices.Clone(base), "--assignee", o.Actor))
		if o.Approver == "" || o.Approver == o.Actor {
			reads = append(reads, append(slices.Clone(base), "-l", api.ApproverLabelPrefix+o.Actor))
		}
	}
	var out []Item
	seen := map[string]bool{}
	for _, args := range reads {
		args = append(args, labels...)
		items, err := c.readItems(ctx, who, "list the work reached by "+o.Actor, args)
		if err != nil {
			return nil, err
		}
		switch {
		case o.Kind == ListReady:
		case o.Kind == ListBlocked:
			items = slices.DeleteFunc(items, func(it Item) bool { return it.Type != taskType && it.Type != goalType })
		case o.Done:
			items = DropClosed(items)
		case !o.All:
			items = DropMarked(items)
		}
		if o.Kind != ListReady && o.Kind != ListBlocked && (o.Approver != "" || o.Done) {
			items = DropUnmarkedGoals(items)
		}
		for _, it := range items {
			if isReach(it, o.Actor) && !seen[it.ID] {
				seen[it.ID] = true
				out = append(out, it)
			}
		}
	}
	return out, nil
}

// withReach adds to out (the items of the goals) the reach of o.Actor, and for the tree forms the goals of those
// tasks as context, goals first; out stays within ListLimit.
func (c *Client) withReach(ctx context.Context, who string, o ScopedOptions, out []Item) ([]Item, error) {
	if o.Actor == "" {
		return out, nil
	}
	reach, err := c.reachItems(ctx, who, o)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, it := range out {
		have[it.ID] = true
	}
	tree := o.Kind == ListOpen && o.Approver == "" && !o.Done
	var parents, tasks []Item
	for _, it := range reach {
		if have[it.ID] {
			continue
		}
		have[it.ID] = true
		tasks = append(tasks, it)
		if !tree || it.Parent == "" || have[it.Parent] {
			continue
		}
		have[it.Parent] = true
		p, err := c.Show(ctx, who, it.Parent)
		switch {
		case IsNotFound(err):
		case err != nil:
			return nil, err
		case p.Status != statusDone || o.All:
			parents = append(parents, p)
		}
	}
	for _, it := range append(parents, tasks...) {
		if len(out) < ListLimit {
			out = append(out, it)
		}
	}
	return out, nil
}

// reachIn adds to list, from the whole open set, the tasks of o.Actor's reach that the goals did not give, with their goals as context
// ahead of them; list stays within ListLimit.
func reachIn(set, list []Item, o ScopedOptions, projectLabel string) []Item {
	if o.Actor == "" {
		return list
	}
	have := map[string]bool{}
	for _, it := range list {
		have[it.ID] = true
	}
	wanted := o.Tags
	if projectLabel != "" {
		wanted = append([]string{projectLabel}, wanted...)
	}
	byID := map[string]Item{}
	for _, it := range set {
		byID[it.ID] = it
	}
	var parents, tasks []Item
	for _, it := range set {
		if !listable(it) || have[it.ID] || !isReach(it, o.Actor) || !hasLabels(it, wanted) {
			continue
		}
		have[it.ID] = true
		tasks = append(tasks, it)
		if p, ok := byID[it.Parent]; ok && !have[p.ID] && listable(p) {
			have[p.ID] = true
			parents = append(parents, p)
		}
	}
	for _, it := range append(parents, tasks...) {
		if len(list) < ListLimit {
			list = append(list, it)
		}
	}
	return list
}
