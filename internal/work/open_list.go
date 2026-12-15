package work

import (
	"context"
	"fmt"
	"slices"
)

const (
	openSetLimit = 2000
	gateType     = "gate"
	statusPinned = "pinned"
	openStatuses = "open,in_progress,blocked,deferred,pinned,hooked"
)

type OpenList struct {
	Items     []Item
	WaitingOn []Item
}

func WaitingIDs(list []Item) []string {
	listed := make(map[string]bool, len(list))
	for _, it := range list {
		listed[it.ID] = true
	}
	var ids []string
	for _, it := range list {
		for _, id := range it.After() {
			if !listed[id] {
				listed[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (c *Client) openSet(ctx context.Context, who string) ([]Item, bool, error) {
	set, err := c.readItems(ctx, who, "list work", []string{"list", "--json", "--limit", fmt.Sprint(openSetLimit), "--include-gates", "--status", openStatuses})
	if err != nil {
		return nil, false, err
	}
	return set, len(set) < openSetLimit, nil
}

func listable(it Item) bool { return it.Type != gateType && it.Status != statusPinned }

func hasLabels(it Item, labels []string) bool {
	for _, l := range labels {
		if !slices.Contains(it.Labels, l) {
			return false
		}
	}
	return true
}

func waitingIn(set, listed []Item) []Item {
	ids := WaitingIDs(listed)
	slices.Sort(ids)
	byID := make(map[string]Item, len(set))
	for _, it := range set {
		byID[it.ID] = it
	}
	var out []Item
	for _, id := range ids {
		if it, ok := byID[id]; ok && it.Status != statusDone {
			out = append(out, it)
		}
	}
	return out
}

func (c *Client) withWaiting(ctx context.Context, who string, list []Item) (OpenList, error) {
	waiting, err := c.OpenItems(ctx, who, WaitingIDs(list))
	if err != nil {
		return OpenList{}, err
	}
	return OpenList{Items: list, WaitingOn: waiting}, nil
}

func dropMarked(l OpenList) OpenList {
	l.Items = slices.DeleteFunc(l.Items, Item.Marked)
	return l
}

func (c *Client) openList(ctx context.Context, who string, fallback func() ([]Item, error), pick func(set []Item) []Item) (OpenList, error) {
	set, whole, err := c.openSet(ctx, who)
	if err != nil {
		return OpenList{}, err
	}
	if !whole {
		list, err := fallback()
		if err != nil {
			return OpenList{}, err
		}
		l, err := c.withWaiting(ctx, who, list)
		return dropMarked(l), err
	}
	list := pick(set)
	return dropMarked(OpenList{Items: list, WaitingOn: waitingIn(set, list)}), nil
}

func (c *Client) ListOpen(ctx context.Context, who string, o ListOptions) (OpenList, error) {
	labels, err := listLabels(o)
	if err != nil {
		return OpenList{}, err
	}
	return c.openList(ctx, who, func() ([]Item, error) { return c.List(ctx, who, o) }, func(set []Item) []Item {
		var list []Item
		for _, it := range set {
			if len(list) >= ListLimit {
				break
			}
			if listable(it) && hasLabels(it, labels) {
				list = append(list, it)
			}
		}
		return list
	})
}

func (c *Client) ListOpenScoped(ctx context.Context, who string, o ScopedOptions) (OpenList, error) {
	if _, err := tagLabels(o.Tags); err != nil {
		return OpenList{}, err
	}
	goals, names := scopedGoals(o)
	var wanted [][]string
	for _, name := range names {
		l, err := label(name)
		if err != nil {
			return OpenList{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		wanted = append(wanted, append([]string{l}, o.Tags...))
	}
	if o.Actor != "" {
		// What the actor holds or approves, in any project; -p narrows it.
		reach := slices.Clone(o.Tags)
		if o.Project != "" {
			l, err := label(o.Project)
			if err != nil {
				return OpenList{}, fmt.Errorf("%w: %v", ErrInvalid, err)
			}
			reach = append([]string{l}, reach...)
		}
		wanted = append(wanted, reach)
	}
	return c.openList(ctx, who, func() ([]Item, error) { return c.ListScoped(ctx, who, o) }, func(set []Item) []Item {
		var scoped []Item
		for _, it := range set {
			if !listable(it) || (!InScope(it.ID, goals) && !it.ReachedBy(o.Actor)) {
				continue
			}
			scoped = append(scoped, it)
			// The goal of a reached task is listed with it, as context.
			if i := slices.IndexFunc(set, func(p Item) bool { return it.ReachedBy(o.Actor) && p.ID == it.Parent }); i >= 0 && listable(set[i]) {
				scoped = append(scoped, set[i])
			}
		}
		var list []Item
		seen := map[string]bool{}
		for _, labels := range wanted {
			for _, it := range scoped {
				if len(list) >= ListLimit {
					return list
				}
				if !seen[it.ID] && hasLabels(it, labels) {
					seen[it.ID] = true
					list = append(list, it)
				}
			}
		}
		return list
	})
}
