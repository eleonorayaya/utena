package work

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
)

const (
	projectPrefix = "project:"
	ListLimit     = 100
	MaxMoveItems  = 500
)

var (
	ErrInvalid = errors.New("invalid input")

	idPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	tagPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]{0,62}$`)
)

type RuleError struct{ Msg string }

func (e *RuleError) Error() string { return e.Msg }

type MoveError struct {
	ID    string
	Moved int
	Total int
	Err   error
}

func (e *MoveError) Error() string {
	return fmt.Sprintf("stopped at %s: %s; %d of %d items moved; run the same command again to finish", e.ID, errText(e.Err), e.Moved, e.Total)
}

func (e *MoveError) Unwrap() error { return e.Err }

func errText(err error) string {
	var exitErr *bd.ExitError
	if errors.As(err, &exitErr) && exitErr.Stderr != "" {
		return exitErr.Stderr
	}
	return err.Error()
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func ValidateID(id string) error {
	if !idPattern.MatchString(id) {
		return invalid("ID %q must match %s", id, idPattern)
	}
	return nil
}

func ValidateTag(tag string) error {
	if !tagPattern.MatchString(tag) {
		return invalid("tag %q must match %s", tag, tagPattern)
	}
	if strings.HasPrefix(tag, projectPrefix) {
		return invalid("tag %q must not start with %s", tag, projectPrefix)
	}
	return nil
}

func ValidateText(what, text string) error {
	if strings.TrimSpace(text) == "" {
		return invalid("%s must not be empty", what)
	}
	if strings.ContainsAny(text, "\r\n") {
		return invalid("%s must be a single line", what)
	}
	return nil
}

func IsNotFound(err error) bool {
	var exitErr *bd.ExitError
	if !errors.As(err, &exitErr) || exitErr.Status != 1 {
		return false
	}
	return strings.Contains(exitErr.Stderr, "not found") || strings.Contains(exitErr.Stderr, "no issue found")
}

type Dependency struct {
	ID   string
	Type string
}

type Item struct {
	ID           string
	Title        string
	Type         string
	Status       string
	Assignee     string
	Labels       []string
	Parent       string
	Notes        string
	Dependencies []Dependency
}

func (i Item) Projects() []string {
	var out []string
	for _, l := range i.Labels {
		if p, ok := strings.CutPrefix(l, projectPrefix); ok {
			out = append(out, p)
		}
	}
	return out
}

func (i Item) Tags() []string {
	var out []string
	for _, l := range i.Labels {
		if !strings.HasPrefix(l, projectPrefix) {
			out = append(out, l)
		}
	}
	return out
}

func (i Item) After() []string {
	var out []string
	for _, d := range i.Dependencies {
		if d.Type == "blocks" {
			out = append(out, d.ID)
		}
	}
	return out
}

type rawItem struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Type         string   `json:"issue_type"`
	Status       string   `json:"status"`
	Assignee     string   `json:"assignee"`
	Labels       []string `json:"labels"`
	Parent       string   `json:"parent"`
	Notes        string   `json:"notes"`
	Dependencies []struct {
		ID             string `json:"id"`
		DependsOnID    string `json:"depends_on_id"`
		Type           string `json:"type"`
		DependencyType string `json:"dependency_type"`
	} `json:"dependencies"`
}

func (r rawItem) item() Item {
	it := Item{ID: r.ID, Title: r.Title, Type: r.Type, Status: r.Status, Assignee: r.Assignee, Labels: r.Labels, Parent: r.Parent, Notes: r.Notes}
	for _, d := range r.Dependencies {
		other, kind := d.DependsOnID, d.Type
		if other == "" {
			other = d.ID
		}
		if d.DependencyType != "" {
			kind = d.DependencyType
		}
		it.Dependencies = append(it.Dependencies, Dependency{ID: other, Type: kind})
	}
	return it
}

func parseItems(out []byte) ([]Item, error) {
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, errors.New("bd printed output that is not a list of items")
	}
	var raw []rawItem
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, errors.New("bd printed output that is not a list of items")
	}
	items := make([]Item, len(raw))
	for i, r := range raw {
		if r.ID == "" {
			return nil, errors.New("bd printed an item with no id")
		}
		items[i] = r.item()
	}
	return items, nil
}

func (c *Client) Show(ctx context.Context, who, id string) (Item, error) {
	if err := ValidateID(id); err != nil {
		return Item{}, err
	}
	out, err := c.read(ctx, who, "show", id, "--json")
	if err != nil {
		return Item{}, fmt.Errorf("show %s: %w", id, err)
	}
	items, err := parseItems(out)
	if err != nil {
		return Item{}, fmt.Errorf("show %s: %w", id, err)
	}
	if len(items) != 1 {
		return Item{}, fmt.Errorf("show %s: bd printed %d items, not one", id, len(items))
	}
	return items[0], nil
}

func (c *Client) Children(ctx context.Context, who, id string) ([]Item, error) {
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	out, err := c.read(ctx, who, "children", id, "--json")
	if err != nil {
		return nil, fmt.Errorf("list the children of %s: %w", id, err)
	}
	items, err := parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("list the children of %s: %w", id, err)
	}
	return items, nil
}

type ListKind int

const (
	ListOpen ListKind = iota
	ListReady
	ListBlocked
	ListMine
)

type ListOptions struct {
	Project string
	Tags    []string
	Kind    ListKind
}

func (c *Client) List(ctx context.Context, who string, o ListOptions) ([]Item, error) {
	var labels []string
	if o.Project != "" {
		l, err := label(o.Project)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		labels = append(labels, l)
	}
	for _, t := range o.Tags {
		if err := ValidateTag(t); err != nil {
			return nil, err
		}
		labels = append(labels, t)
	}
	var args []string
	switch o.Kind {
	case ListReady:
		args = []string{"ready", "--json", "--limit", fmt.Sprint(ListLimit), "-t", taskType}
	case ListBlocked:
		args = []string{"blocked", "--json"}
	case ListMine:
		args = []string{"list", "--json", "--limit", fmt.Sprint(ListLimit), "--assignee", who}
	default:
		args = []string{"list", "--json", "--limit", fmt.Sprint(ListLimit)}
	}
	for _, l := range labels {
		args = append(args, "-l", l)
	}
	out, err := c.read(ctx, who, args...)
	if err != nil {
		return nil, fmt.Errorf("list work: %w", err)
	}
	items, err := parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("list work: %w", err)
	}
	if o.Kind == ListBlocked {
		tasks := items[:0]
		for _, it := range items {
			if it.Type == taskType {
				tasks = append(tasks, it)
			}
		}
		items = tasks
		if len(items) > ListLimit {
			items = items[:ListLimit]
		}
	}
	return items, nil
}

func createdID(out []byte) (string, error) {
	id := strings.TrimSpace(string(out))
	if !idPattern.MatchString(id) {
		return "", fmt.Errorf("bd printed %q, not a single id", strings.TrimSpace(string(out)))
	}
	return id, nil
}

func (c *Client) NewPiece(ctx context.Context, who, title, project string) (string, error) {
	if err := ValidateText("TITLE", title); err != nil {
		return "", err
	}
	l, err := label(project)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	out, err := c.write(ctx, who, "create", "--title="+title, "-t", "epic", "-l", l, "--silent")
	if err != nil {
		return "", fmt.Errorf("create the piece: %w", err)
	}
	return createdID(out)
}

func (c *Client) NewTask(ctx context.Context, who, title, parent, project string, after, tags []string) (string, error) {
	if err := ValidateText("TITLE", title); err != nil {
		return "", err
	}
	if err := ValidateID(parent); err != nil {
		return "", err
	}
	if project != "" {
		if err := api.ValidateProjectName(project); err != nil {
			return "", fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	for _, id := range after {
		if err := ValidateID(id); err != nil {
			return "", err
		}
	}
	for _, t := range tags {
		if err := ValidateTag(t); err != nil {
			return "", err
		}
	}
	p, err := c.Show(ctx, who, parent)
	if err != nil {
		return "", err
	}
	owned := p.Projects()
	switch {
	case len(owned) == 0:
		return "", &RuleError{Msg: parent + " has no project label"}
	case len(owned) > 1:
		return "", &RuleError{Msg: parent + " has more than one project label"}
	case project != "" && project != owned[0]:
		return "", &RuleError{Msg: fmt.Sprintf("%s belongs to project %s, not %s", parent, owned[0], project)}
	}
	labels := strings.Join(append([]string{projectPrefix + owned[0]}, tags...), ",")
	args := []string{"create", "--title=" + title, "-t", taskType, "--parent", parent}
	if len(after) > 0 {
		args = append(args, "--deps", strings.Join(after, ","))
	}
	args = append(args, "-l", labels, "--silent")
	out, err := c.write(ctx, who, args...)
	if err != nil {
		return "", fmt.Errorf("create the task: %w", err)
	}
	return createdID(out)
}

func (c *Client) Note(ctx context.Context, who, id, text string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if err := ValidateText("TEXT", text); err != nil {
		return err
	}
	if _, err := c.write(ctx, who, "note", id, "--", text); err != nil {
		return fmt.Errorf("add a note to %s: %w", id, err)
	}
	return nil
}

func (c *Client) Tag(ctx context.Context, who, id string, tags []string, remove bool) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if len(tags) == 0 {
		return invalid("at least one TAG is required")
	}
	for _, t := range tags {
		if err := ValidateTag(t); err != nil {
			return err
		}
	}
	verb := "add"
	if remove {
		verb = "remove"
	}
	if _, err := c.write(ctx, who, "label", verb, id, strings.Join(tags, ",")); err != nil {
		return fmt.Errorf("label %s: %w", id, err)
	}
	return nil
}

func (c *Client) Close(ctx context.Context, who, id, reason string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	args := []string{"close", id}
	if reason != "" {
		if err := ValidateText("REASON", reason); err != nil {
			return err
		}
		args = append(args, "--reason="+reason)
	}
	if _, err := c.write(ctx, who, args...); err != nil {
		return fmt.Errorf("close %s: %w", id, err)
	}
	return nil
}

func (c *Client) Move(ctx context.Context, who, id, project string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	target, err := label(project)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	root, err := c.Show(ctx, who, id)
	if err != nil {
		return err
	}
	if root.Parent != "" {
		return &RuleError{Msg: fmt.Sprintf("%s is a task of %s; move the piece", id, root.Parent)}
	}
	tree, err := c.walk(ctx, who, root)
	if err != nil {
		return err
	}
	for i, it := range tree {
		if err := c.relabel(ctx, who, it, target); err != nil {
			return &MoveError{ID: it.ID, Moved: i, Total: len(tree), Err: err}
		}
	}
	return nil
}

func (c *Client) walk(ctx context.Context, who string, root Item) ([]Item, error) {
	seen := map[string]bool{}
	var tree []Item
	var visit func(Item) error
	visit = func(it Item) error {
		if seen[it.ID] {
			return nil
		}
		seen[it.ID] = true
		tree = append(tree, it)
		if len(tree) > MaxMoveItems {
			return &RuleError{Msg: fmt.Sprintf("%s has more than %d items; nothing was changed", root.ID, MaxMoveItems)}
		}
		kids, err := c.Children(ctx, who, it.ID)
		if err != nil {
			return err
		}
		unseen := 0
		for _, k := range kids {
			if !seen[k.ID] {
				unseen++
			}
		}
		if len(tree)+unseen > MaxMoveItems {
			return &RuleError{Msg: fmt.Sprintf("%s has more than %d items; nothing was changed", root.ID, MaxMoveItems)}
		}
		for _, k := range kids {
			if err := visit(k); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(root); err != nil {
		return nil, err
	}
	return tree, nil
}

func (c *Client) relabel(ctx context.Context, who string, it Item, target string) error {
	has := false
	var old []string
	for _, l := range it.Labels {
		if !strings.HasPrefix(l, projectPrefix) {
			continue
		}
		if l == target {
			has = true
			continue
		}
		if strings.ContainsAny(l, ", \t\r\n") {
			return fmt.Errorf("label %q on %s cannot be removed safely", l, it.ID)
		}
		old = append(old, l)
	}
	if !has {
		if _, err := c.write(ctx, who, "label", "add", it.ID, target); err != nil {
			return fmt.Errorf("add %s to %s: %w", target, it.ID, err)
		}
	}
	if len(old) > 0 {
		if _, err := c.write(ctx, who, "label", "remove", it.ID, strings.Join(old, ",")); err != nil {
			return fmt.Errorf("remove the old project label from %s: %w", it.ID, err)
		}
	}
	return nil
}
