package work

import (
	"context"
	"fmt"
	"strings"
)

// OpenSet lists every item bd calls open, wait gates included. An answer that may be cut at the limit is
// an error, so a caller that acts on the whole set never acts on a part of it.
func (c *Client) OpenSet(ctx context.Context, who string) ([]Item, error) {
	set, whole, err := c.openSet(ctx, who)
	if err != nil {
		return nil, err
	}
	if !whole {
		return nil, fmt.Errorf("list work: %d open items or more, too many to read at once", openSetLimit)
	}
	return set, nil
}

// AddNote adds the note to the item unless the item's notes already hold it.
func (c *Client) AddNote(ctx context.Context, who string, it Item, note string) error {
	return c.addNote(ctx, who, it, note)
}

// Relabel removes the labels in remove one by one, then adds the labels in add in one call. It does not
// apply the tag rules: it is for the reserved labels the server itself writes.
func (c *Client) Relabel(ctx context.Context, who, id string, add, remove []string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	for _, l := range remove {
		if _, err := c.write(ctx, who, "label", "remove", id, l); err != nil {
			return fmt.Errorf("remove the label %s of %s: %w", l, id, err)
		}
	}
	if len(add) > 0 {
		if _, err := c.write(ctx, who, "label", "add", id, strings.Join(add, ",")); err != nil {
			return fmt.Errorf("add labels to %s: %w", id, err)
		}
	}
	return nil
}
