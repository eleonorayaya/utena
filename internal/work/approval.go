package work

import (
	"context"
	"fmt"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

// Marked reports an item that its assignee has marked done and that waits for its approver.
func (i Item) Marked() bool { return i.Status != statusDone && i.HasTag(api.DoneLabel) }

// ApproverLabel is the approver named by the item's label ("none" included), if it has one.
func (i Item) ApproverLabel() (string, bool) {
	for _, l := range i.Labels {
		if a, ok := strings.CutPrefix(l, api.ApproverLabelPrefix); ok {
			return a, true
		}
	}
	return "", false
}

// ReachedBy says whether who holds the item or its approver label names who: the tasks in an agent caller's scope besides its goals (G7).
func (i Item) ReachedBy(who string) bool {
	if who == "" {
		return false
	}
	a, ok := i.ApproverLabel()
	return i.Assignee == who || (ok && a == who)
}

// Approver is the effective approver; for an item with no label it is the creator, and the bool says so.
func (i Item) Approver() (string, bool) {
	if a, ok := i.ApproverLabel(); ok {
		return a, false
	}
	return i.Creator, i.Creator != ""
}

func approverLabel(approver string) (string, error) {
	if approver == "" || strings.ContainsAny(approver, " ,\t\r\n") {
		return "", invalid("the approver %q is not valid", approver)
	}
	return api.ApproverLabelPrefix + approver, nil
}

// MarkedRelease is the refusal to free an item that awaits approval: its assignee and status stay.
func MarkedRelease(id string) error {
	return &RuleError{Msg: id + " is done and awaits approval: use work approve or work send-back, not release"}
}

func (c *Client) SetAssignee(ctx context.Context, id, assignee string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if _, err := c.write(ctx, actor, "update", id, "--assignee", assignee); err != nil {
		return fmt.Errorf("set the holder of %s: %w", id, err)
	}
	return nil
}

func validateFeedback(what, text string) error {
	if text == "" {
		return nil
	}
	if err := api.ValidateFeedback(what, text); err != nil {
		return invalid("%v", err)
	}
	return nil
}

func (c *Client) openChildren(ctx context.Context, who string, it Item) error {
	kids, err := c.Children(ctx, who, it.ID)
	if err != nil {
		return err
	}
	var open []string
	for _, k := range kids {
		if k.Status != statusDone {
			open = append(open, k.ID)
		}
	}
	if len(open) > 0 {
		return &RuleError{Msg: fmt.Sprintf("%s has open tasks (%s): close them first", it.ID, strings.Join(open, ", "))}
	}
	return nil
}

func (c *Client) addNote(ctx context.Context, who string, it Item, note string) error {
	if strings.Contains(it.Notes, note) {
		return nil
	}
	if _, err := c.write(ctx, who, "note", it.ID, "--", note); err != nil {
		return fmt.Errorf("add a note to %s: %w", it.ID, err)
	}
	return nil
}

// closeWith closes the item with the reason "PREFIX[: TEXT]"; a long text goes in full to a note.
func (c *Client) closeWith(ctx context.Context, who string, it Item, prefix, text string, force bool) error {
	reason, full := answerReason(prefix, text)
	if full {
		if err := c.addNote(ctx, who, it, prefix+":\n"+text); err != nil {
			return err
		}
	}
	args := []string{"close", it.ID}
	if force {
		args = append(args, "--force")
	}
	if _, err := c.write(ctx, who, append(args, "--reason="+reason)...); err != nil {
		return fmt.Errorf("close %s: %w", it.ID, err)
	}
	return nil
}

func workKind(it Item) string {
	if it.Type != taskType && it.Type != "epic" {
		return ""
	}
	return TypeName(it)
}

func (c *Client) shown(ctx context.Context, who, id string) (Item, error) {
	if err := ValidateID(id); err != nil {
		return Item{}, err
	}
	it, err := c.Show(ctx, who, id)
	if err != nil {
		return Item{}, err
	}
	if workKind(it) == "" {
		return Item{}, &RuleError{Msg: fmt.Sprintf("%s is a %s; only tasks and goals can be done", id, it.Type)}
	}
	if it.Status == statusDone {
		return Item{}, &RuleError{Msg: id + " is closed"}
	}
	return it, nil
}

// Done marks a task done for its approver, or closes it when it has none. A goal closes at once. Only the assignee
// can do it, except that a goal can also be closed by someone with manage on it (see ByManage).
func (c *Client) Done(ctx context.Context, who, id, reason string) error {
	if err := validateFeedback("REASON", reason); err != nil {
		return err
	}
	it, err := c.shown(ctx, who, id)
	if err != nil {
		return err
	}
	switch {
	case it.Marked():
		return &RuleError{Msg: id + " is already done and awaits approval"}
	case it.Assignee != who && (it.Type != goalType || !byManage(ctx)):
		holder := it.Assignee
		if holder == "" {
			holder = "nobody"
		}
		return &RuleError{Msg: fmt.Sprintf("%s is held by %s, not %s: only its assignee can mark it done", id, holder, who)}
	case it.Status != statusInProgress && it.Status != statusOpen:
		return &RuleError{Msg: fmt.Sprintf("%s is %s: only an open or in-progress item can be done", id, it.Status)}
	}
	if err := c.openChildren(ctx, who, it); err != nil {
		return err
	}
	if it.Type == goalType {
		// A goal is never marked for approval: it closes at once.
		return c.closeWith(ctx, who, it, "done by "+who, reason, false)
	}
	approver, legacy := it.Approver()
	if approver == "" {
		return &RuleError{Msg: id + " has no approver"}
	}
	if approver == api.ApproverNone {
		return c.closeWith(ctx, who, it, "done by "+who, reason, false)
	}
	if reason != "" {
		if err := c.addNote(ctx, who, it, "Done by "+who+": "+reason); err != nil {
			return err
		}
	}
	labels := []string{api.DoneLabel}
	if legacy {
		labels = []string{api.ApproverLabelPrefix + approver, api.DoneLabel}
	}
	if _, err := c.write(ctx, who, "label", "add", id, strings.Join(labels, ",")); err != nil {
		return fmt.Errorf("mark %s done: %w", id, err)
	}
	return nil
}

type byManageKey struct{}

// ByManage marks a request whose right to close a goal was decided by a manage grant, so the goal's holder no
// longer limits it. Done ignores it for a task.
func ByManage(ctx context.Context) context.Context {
	return context.WithValue(ctx, byManageKey{}, true)
}

func byManage(ctx context.Context) bool { return ctx.Value(byManageKey{}) == true }

type byGrantKey struct{}

// ByGrant marks a request whose right to approve was decided by a grant, so the approver label no longer limits it.
func ByGrant(ctx context.Context) context.Context { return context.WithValue(ctx, byGrantKey{}, true) }

func (c *Client) awaiting(ctx context.Context, who, id string) (Item, error) {
	it, err := c.shown(ctx, who, id)
	if err != nil {
		return Item{}, err
	}
	if !it.Marked() {
		return Item{}, &RuleError{Msg: id + " is not marked done: nothing awaits approval"}
	}
	if byGrant, _ := ctx.Value(byGrantKey{}).(bool); byGrant {
		return it, nil
	}
	if approver, _ := it.Approver(); approver != who {
		return Item{}, &RuleError{Msg: fmt.Sprintf("%s awaits approval by %s, not %s", id, approver, who)}
	}
	return it, nil
}

// Approve closes a marked item; who must be its approver.
func (c *Client) Approve(ctx context.Context, who, id, reason string) error {
	if err := validateFeedback("REASON", reason); err != nil {
		return err
	}
	it, err := c.awaiting(ctx, who, id)
	if err != nil {
		return err
	}
	return c.closeWith(ctx, who, it, "approved by "+who, reason, true)
}

// SendBack takes the mark off an item and tells its assignee why; the item stays assigned.
func (c *Client) SendBack(ctx context.Context, who, id, reason string) error {
	if reason == "" {
		return invalid("--reason is required to send an item back")
	}
	if err := validateFeedback("REASON", reason); err != nil {
		return err
	}
	it, err := c.awaiting(ctx, who, id)
	if err != nil {
		return err
	}
	if err := c.addNote(ctx, who, it, "Sent back by "+who+": "+reason); err != nil {
		return err
	}
	if _, err := c.write(ctx, who, "label", "remove", id, api.DoneLabel); err != nil {
		return fmt.Errorf("send %s back: %w", id, err)
	}
	return nil
}
