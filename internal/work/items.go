package work

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/bd"
)

const (
	projectPrefix = "project:"
	ListLimit     = api.WorkListLimit
	MaxMoveItems  = 500
)

var (
	ErrInvalid = errors.New("invalid input")

	idPattern = api.ItemIDPattern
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
	if err := api.ValidateItemID(id); err != nil {
		return invalid("%v", err)
	}
	return nil
}

func ValidateTag(tag string) error {
	if err := api.ValidateTag(tag); err != nil {
		return invalid("%v", err)
	}
	return nil
}

func ValidateText(what, text string) error {
	if err := api.ValidateText(what, text); err != nil {
		return invalid("%v", err)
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
	ID     string
	Type   string
	Status string
}

type Item struct {
	ID       string
	Title    string
	Type     string
	Status   string
	Assignee string
	// StoredAssignee is what bd holds when Assignee has been read as another name, else "".
	StoredAssignee string
	Labels         []string
	Parent         string
	Description    string
	Acceptance     string
	Notes          string
	CloseReason    string
	Creator        string
	CreatedAt      *time.Time
	UpdatedAt      *time.Time
	ClosedAt       *time.Time
	AwaitType      string
	AwaitID        string
	Links          []string
	Dependencies   []Dependency
}

// Holder is the assignee as bd stores it, which is the actor to unclaim as.
func (i Item) Holder() string {
	if i.StoredAssignee != "" {
		return i.StoredAssignee
	}
	return i.Assignee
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
		if !strings.HasPrefix(l, projectPrefix) && !strings.HasPrefix(l, api.ReservedLabelPrefix) {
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

func (i Item) NotReady() string {
	if i.Type != taskType {
		kind := i.Type
		if kind == "epic" {
			kind = "goal"
		}
		return fmt.Sprintf("it is a %s, not a task", kind)
	}
	if i.Marked() {
		return "it is awaiting approval"
	}
	if i.Status != statusOpen {
		return fmt.Sprintf("its status is %s, not %s", i.Status, statusOpen)
	}
	for _, d := range i.Dependencies {
		if d.Type == "blocks" && d.Status != statusDone {
			return fmt.Sprintf("it waits for %s (%s)", d.ID, d.Status)
		}
	}
	return ""
}

func TypeName(it Item) string {
	if it.Type == "epic" {
		return "goal"
	}
	return it.Type
}

func (i Item) API() api.WorkItem {
	out := api.WorkItem{ID: i.ID, Title: i.Title, Type: TypeName(i), Status: i.Status, Assignee: i.Assignee, Parent: i.Parent, Description: i.Description, Acceptance: i.Acceptance, Notes: i.Notes, CloseReason: i.CloseReason, Creator: i.Creator, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, ClosedAt: i.ClosedAt, AwaitType: i.AwaitType, AwaitID: i.AwaitID, Projects: i.Projects(), Tags: i.Tags(), After: i.After()}
	out.Approver, out.ApproverDefault = i.Approver()
	out.Done = i.Marked()
	out.Links = i.Links
	if out.Projects == nil {
		out.Projects = []string{}
	}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if out.After == nil {
		out.After = []string{}
	}
	return out
}

func InScope(id string, goals []api.Goal) bool {
	for _, p := range goals {
		if id == p.ID || strings.HasPrefix(id, p.ID+".") {
			return true
		}
	}
	return false
}

type rawItem struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Type         string       `json:"issue_type"`
	Status       string       `json:"status"`
	Assignee     string       `json:"assignee"`
	Labels       []string     `json:"labels"`
	Parent       string       `json:"parent"`
	Description  string       `json:"description"`
	Acceptance   string       `json:"acceptance_criteria"`
	Notes        string       `json:"notes"`
	CloseReason  string       `json:"close_reason"`
	CreatedBy    string       `json:"created_by"`
	CreatedAt    *time.Time   `json:"created_at"`
	UpdatedAt    *time.Time   `json:"updated_at"`
	ClosedAt     *time.Time   `json:"closed_at"`
	AwaitType    string       `json:"await_type"`
	AwaitID      string       `json:"await_id"`
	Metadata     itemMetadata `json:"metadata"`
	Dependencies []struct {
		ID             string `json:"id"`
		DependsOnID    string `json:"depends_on_id"`
		Type           string `json:"type"`
		DependencyType string `json:"dependency_type"`
		Status         string `json:"status"`
	} `json:"dependencies"`
}

type itemMetadata struct {
	Creator   string
	AwaitType string
	AwaitID   string
	Links     []string
}

func (m *itemMetadata) UnmarshalJSON(data []byte) error {
	var fields map[string]any
	if json.Unmarshal(data, &fields) != nil {
		return nil
	}
	m.Creator, _ = fields["creator"].(string)
	m.AwaitType, _ = fields["await_type"].(string)
	m.AwaitID, _ = fields["await_id"].(string)
	m.Links = linksOf(fields["links"])
	return nil
}

func (r rawItem) item() Item {
	it := Item{ID: r.ID, Title: r.Title, Type: r.Type, Status: r.Status, Assignee: r.Assignee, Labels: r.Labels, Parent: r.Parent, Description: r.Description, Acceptance: r.Acceptance, Notes: r.Notes, CloseReason: r.CloseReason, Creator: cmp.Or(r.CreatedBy, r.Metadata.Creator), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ClosedAt: r.ClosedAt, AwaitType: cmp.Or(r.AwaitType, r.Metadata.AwaitType), AwaitID: cmp.Or(r.AwaitID, r.Metadata.AwaitID)}
	it.Links = r.Metadata.Links
	for _, d := range r.Dependencies {
		other, kind := d.DependsOnID, d.Type
		if other == "" {
			other = d.ID
		}
		if d.DependencyType != "" {
			kind = d.DependencyType
		}
		it.Dependencies = append(it.Dependencies, Dependency{ID: other, Type: kind, Status: d.Status})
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
	items, err := c.parseItems(out)
	if err != nil {
		return Item{}, fmt.Errorf("show %s: %w", id, err)
	}
	if len(items) != 1 {
		return Item{}, fmt.Errorf("show %s: bd printed %d items, not one", id, len(items))
	}
	return items[0], nil
}

func (c *Client) OpenItems(ctx context.Context, who string, ids []string) ([]Item, error) {
	args := []string{"show"}
	for _, id := range ids {
		if ValidateID(id) == nil {
			args = append(args, id)
		}
	}
	if len(args) == 1 {
		return nil, nil
	}
	found, err := c.readItems(ctx, who, "show "+strings.Join(args[1:], " "), append(args, "--json"))
	if IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(it Item) bool { return it.Status == statusDone }), nil
}

func (c *Client) Children(ctx context.Context, who, id string) ([]Item, error) {
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	out, err := c.read(ctx, who, "children", id, "--json")
	if err != nil {
		return nil, fmt.Errorf("list the children of %s: %w", id, err)
	}
	items, err := c.parseItems(out)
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
	Project  string
	Tags     []string
	Kind     ListKind
	All      bool
	Assignee string
	Approver string
	Done     bool
}

// filterLabels are the labels the approval filters add to a bd list.
func filterLabels(approver string, done bool) []string {
	var labels []string
	if approver != "" {
		labels = append(labels, api.ApproverLabelPrefix+approver)
	}
	if done {
		labels = append(labels, api.DoneLabel)
	}
	return labels
}

// DropClosed keeps the items that are not closed: a marked item that is closed is no longer awaiting anything.
func DropClosed(list []Item) []Item {
	return slices.DeleteFunc(list, func(it Item) bool { return it.Status == statusDone })
}

// DropUnmarkedGoals keeps tasks and the goals that were marked done before goals stopped awaiting approval:
// approval lists show tasks only, besides those goals.
func DropUnmarkedGoals(list []Item) []Item {
	return slices.DeleteFunc(list, func(it Item) bool { return it.Type == goalType && !it.Marked() })
}

// DropMarked keeps the items that are not marked done: a marked item is awaiting approval, so it is off the assignee's to-do list.
func DropMarked(list []Item) []Item {
	return slices.DeleteFunc(list, Item.Marked)
}

func listLabels(o ListOptions) ([]string, error) {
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
	return labels, nil
}

func (c *Client) List(ctx context.Context, who string, o ListOptions) ([]Item, error) {
	items, err := c.list(ctx, who, o)
	// After a hand-over the person's own list (mine, or filtered to the person) also holds what is stored as owner.
	asked := o.Assignee
	if o.Kind == ListMine {
		asked = who
	}
	if err != nil || c.alias == "" || asked != c.alias || (o.Kind != ListMine && o.Kind != ListOpen) {
		return items, err
	}
	stored, err := c.listStored(ctx, who, o)
	if err != nil {
		return nil, err
	}
	items = mergeByID(items, stored)
	if len(items) > ListLimit {
		items = items[:ListLimit]
	}
	return items, nil
}

// listStored is the same list for the actor the hand-over replaced: what bd holds as owner.
func (c *Client) listStored(ctx context.Context, who string, o ListOptions) ([]Item, error) {
	if o.Kind == ListMine {
		return c.list(ctx, actor, o)
	}
	o.Assignee = actor
	return c.list(ctx, who, o)
}

func (c *Client) list(ctx context.Context, who string, o ListOptions) ([]Item, error) {
	labels, err := listLabels(o)
	if err != nil {
		return nil, err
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
		if o.All {
			args = append(args, "--all")
		}
		if o.Assignee != "" {
			args = append(args, "--assignee", o.Assignee)
		}
		labels = append(labels, filterLabels(o.Approver, o.Done)...)
	}
	for _, l := range labels {
		args = append(args, "-l", l)
	}
	out, err := c.read(ctx, who, args...)
	if err != nil {
		return nil, fmt.Errorf("list work: %w", err)
	}
	items, err := c.parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("list work: %w", err)
	}
	if o.Done {
		items = DropClosed(items)
	} else if o.Kind == ListOpen && !o.All {
		items = DropMarked(items)
	}
	if o.Approver != "" || o.Done {
		items = DropUnmarkedGoals(items)
	}
	if o.Kind == ListBlocked {
		tasks := items[:0]
		for _, it := range items {
			if it.Type == taskType || it.Type == goalType {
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

// Text is the optional description and acceptance text of a new item.
type Text struct{ Description, Acceptance string }

func (t Text) validate() error {
	if t.Description != "" {
		if err := ValidateBody("DESCRIPTION", t.Description); err != nil {
			return err
		}
	}
	if t.Acceptance != "" {
		if err := ValidateBody("ACCEPTANCE", t.Acceptance); err != nil {
			return err
		}
	}
	return nil
}

func (t Text) args() []string {
	var out []string
	if t.Description != "" {
		out = append(out, "--description="+t.Description)
	}
	if t.Acceptance != "" {
		out = append(out, "--acceptance="+t.Acceptance)
	}
	return out
}

func textOf(text []Text) Text {
	if len(text) == 0 {
		return Text{}
	}
	return text[0]
}

func ValidateBody(what, text string) error {
	if err := api.ValidateBody(what, text); err != nil {
		return invalid("%v", err)
	}
	return nil
}

// SetText replaces the description and the acceptance text of an item that are not nil.
func (c *Client) SetText(ctx context.Context, who, id string, description, acceptance *string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	var t Text
	if description != nil {
		t.Description = *description
		if t.Description == "" {
			return invalid("DESCRIPTION must not be empty, and its first line must not be empty")
		}
	}
	if acceptance != nil {
		t.Acceptance = *acceptance
		if t.Acceptance == "" {
			return invalid("ACCEPTANCE must not be empty, and its first line must not be empty")
		}
	}
	if description == nil && acceptance == nil {
		return invalid("a description or an acceptance text is required")
	}
	if err := t.validate(); err != nil {
		return err
	}
	if _, err := c.write(ctx, who, append([]string{"update", id}, t.args()...)...); err != nil {
		return fmt.Errorf("set the text of %s: %w", id, err)
	}
	return nil
}

func (c *Client) NewGoal(ctx context.Context, who, title, project, approver string, after, links []string, text ...Text) (string, error) {
	if err := textOf(text).validate(); err != nil {
		return "", err
	}
	if err := ValidateText("TITLE", title); err != nil {
		return "", err
	}
	al, err := approverLabel(approver)
	if err != nil {
		return "", err
	}
	l, err := label(project)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := validateIDs(after); err != nil {
		return "", err
	}
	args := []string{"create", "--title=" + title, "-t", goalType}
	if len(after) > 0 {
		args = append(args, "--deps", strings.Join(after, ","))
	}
	extra, err := createLinkArgs(links)
	if err != nil {
		return "", err
	}
	args = append(append(args, "-l", l+","+al, "--silent"), textOf(text).args()...)
	args = append(args, extra...)
	if c.goalID == nil {
		out, err := c.write(ctx, who, args...)
		if err != nil {
			return "", fmt.Errorf("create the goal: %w", err)
		}
		return createdID(out)
	}
	var taken string
	for range goalIDTries {
		id, err := c.goalID(ctx, project)
		if err != nil {
			return "", err
		}
		taken = id
		out, err := c.write(ctx, who, append(slices.Clone(args), "--id="+id)...)
		if isDuplicateID(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("create the goal: %w", err)
		}
		return createdID(out)
	}
	return "", apperror.New(apperror.Conflict, "id "+taken+" exists in the work database")
}

// goalIDTries is how many numbers NewGoal takes when bd says the id exists already.
const goalIDTries = 3

func isDuplicateID(err error) bool {
	var exitErr *bd.ExitError
	return errors.As(err, &exitErr) && (exitErr.Code == "already_exists" || strings.Contains(exitErr.Stderr, "already exists"))
}

func (c *Client) NewTask(ctx context.Context, who, title, parent, project, approver string, after, tags, links []string, text ...Text) (string, error) {
	if err := textOf(text).validate(); err != nil {
		return "", err
	}
	if err := ValidateText("TITLE", title); err != nil {
		return "", err
	}
	al, err := approverLabel(approver)
	if err != nil {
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
	if err := validateIDs(after); err != nil {
		return "", err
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
	labels := strings.Join(append([]string{projectPrefix + owned[0], al}, tags...), ",")
	args := []string{"create", "--title=" + title, "-t", taskType, "--parent", parent}
	if len(after) > 0 {
		args = append(args, "--deps", strings.Join(after, ","))
	}
	args = append(args, "-l", labels, "--silent")
	args = append(args, textOf(text).args()...)
	extra, err := createLinkArgs(links)
	if err != nil {
		return "", err
	}
	out, err := c.write(ctx, who, append(args, extra...)...)
	if err != nil {
		return "", fmt.Errorf("create the task: %w", err)
	}
	id, err := createdID(out)
	if err != nil {
		return "", err
	}
	if p.Marked() {
		// A parent that awaits approval has new work under it: take the mark off, and its holder keeps it.
		if _, err := c.write(ctx, who, "label", "remove", parent, api.DoneLabel); err != nil {
			return id, fmt.Errorf("reopen %s: %w", parent, err)
		}
	}
	return id, nil
}

func (c *Client) NewWait(ctx context.Context, who, id, text, link string) (string, error) {
	if err := ValidateID(id); err != nil {
		return "", err
	}
	if err := ValidateText("TEXT", text); err != nil {
		return "", err
	}
	if link != "" {
		if err := ValidateText("LINK", link); err != nil {
			return "", err
		}
	}
	it, err := c.Show(ctx, who, id)
	if err != nil {
		return "", err
	}
	if it.Type != taskType {
		return "", invalid("a wait goes with a task, and %s is a %s", id, TypeName(it))
	}
	args := []string{"gate", "create", "--type", "human", "--blocks", id, "--title=" + text}
	if link != "" {
		args = append(args, "--await-id="+link)
	}
	out, err := c.write(ctx, who, append(args, "--json")...)
	if err != nil {
		return "", fmt.Errorf("make a wait on %s: %w", id, err)
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &made); err != nil || !idPattern.MatchString(made.ID) {
		return "", errors.New("bd printed output that is not a gate")
	}
	return made.ID, nil
}

// approve and send-back (work done, approve, send-back) close with the reason this builds.
const answerReasonMax = 255

const answerNoteSuffix = " (full text in the notes)"

func answerReason(answer, text string) (reason string, full bool) {
	if text == "" {
		return answer, false
	}
	reason = answer + ": " + text
	if !strings.ContainsAny(text, "\n\t") && utf8.RuneCountInString(reason) <= answerReasonMax {
		return reason, false
	}
	first := ""
	for _, line := range strings.Split(text, "\n") {
		if first = strings.Join(strings.Fields(line), " "); first != "" {
			break
		}
	}
	prefix := answer + ": "
	room := answerReasonMax - utf8.RuneCountInString(prefix) - utf8.RuneCountInString(answerNoteSuffix)
	if runes := []rune(first); len(runes) > room {
		first = strings.TrimRight(string(runes[:room-1]), " ") + "…"
	}
	return prefix + first + answerNoteSuffix, true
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

// EditNote replaces note N (as work show numbers them) with text; a nil text removes it.
// It reads the notes and writes them all back, so a note added at the same moment can be lost.
func (c *Client) EditNote(ctx context.Context, who, id string, n int, text *string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if text != nil {
		if err := ValidateText("TEXT", *text); err != nil {
			return err
		}
	}
	it, err := c.Show(ctx, who, id)
	if err != nil {
		return err
	}
	lines := api.NoteLines(it.Notes)
	if n < 1 || n > len(lines) {
		return invalid("%s has %d notes: there is no note %d", id, len(lines), n)
	}
	if text == nil {
		lines = slices.Delete(lines, n-1, n)
	} else {
		lines[n-1] = *text
	}
	if _, err := c.write(ctx, who, "update", id, "--notes="+strings.Join(lines, "\n")); err != nil {
		return fmt.Errorf("change note %d of %s: %w", n, id, err)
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

func validateIDs(ids []string) error {
	for _, id := range ids {
		if err := ValidateID(id); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) Retitle(ctx context.Context, who, id, title string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if err := ValidateText("TITLE", title); err != nil {
		return err
	}
	if _, err := c.write(ctx, who, "update", id, "--title="+title); err != nil {
		return fmt.Errorf("retitle %s: %w", id, err)
	}
	return nil
}

func (c *Client) AddAfter(ctx context.Context, who, id string, deps []string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if len(deps) == 0 {
		return invalid("at least one ID to wait for is required")
	}
	if err := validateIDs(deps); err != nil {
		return err
	}
	it, err := c.Show(ctx, who, id)
	if err != nil {
		return err
	}
	if it.Type != taskType && it.Type != goalType {
		return invalid("after goes with a task or a goal, and %s is a %s", id, TypeName(it))
	}
	if err := refuseOwnTree(it, deps); err != nil {
		return err
	}
	for _, dep := range deps {
		if _, err := c.write(ctx, who, "dep", "add", id, dep); err != nil {
			return fmt.Errorf("make %s wait for %s: %w", id, dep, err)
		}
	}
	return nil
}

func (c *Client) RemoveAfter(ctx context.Context, who, id, dep string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if err := ValidateID(dep); err != nil {
		return err
	}
	if _, err := c.write(ctx, who, "dep", "rm", id, dep); err != nil {
		return fmt.Errorf("stop %s waiting for %s: %w", id, dep, err)
	}
	return nil
}

func (c *Client) Close(ctx context.Context, who, id, reason string, force bool) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	args := []string{"close", id}
	if reason != "" {
		if err := ValidateText("REASON", reason); err != nil {
			return err
		}
	}
	if force {
		it, err := c.Show(ctx, who, id)
		if err != nil {
			return err
		}
		if it.Type != taskType {
			return invalid("--force is for a task, and %s is a %s: close or cancel its tasks first", id, TypeName(it))
		}
		args = append(args, "--force")
	}
	if reason != "" {
		args = append(args, "--reason="+reason)
	}
	if _, err := c.write(ctx, who, args...); err != nil {
		return fmt.Errorf("close %s: %w", id, err)
	}
	return nil
}

func (c *Client) Claim(ctx context.Context, who, id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if _, err := c.write(ctx, who, "update", id, "--claim"); err != nil {
		return fmt.Errorf("claim %s: %w", id, err)
	}
	return nil
}

func (c *Client) Unclaim(ctx context.Context, who, id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if _, err := c.write(ctx, who, "unclaim", id); err != nil {
		return fmt.Errorf("release %s: %w", id, err)
	}
	return nil
}

func tagLabels(tags []string) ([]string, error) {
	var args []string
	for _, t := range tags {
		if err := ValidateTag(t); err != nil {
			return nil, err
		}
		args = append(args, "-l", t)
	}
	return args, nil
}

func (c *Client) ClaimReady(ctx context.Context, who, goal string, tags []string) ([]Item, error) {
	if err := ValidateID(goal); err != nil {
		return nil, err
	}
	labels, err := tagLabels(tags)
	if err != nil {
		return nil, err
	}
	args := append([]string{"ready", "--parent", goal, "-t", taskType}, labels...)
	out, err := c.write(ctx, who, append(args, "--claim", "--json", "--limit", "1")...)
	if err != nil {
		return nil, fmt.Errorf("claim a ready task of %s: %w", goal, err)
	}
	items, err := c.parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("claim a ready task of %s: %w", goal, err)
	}
	for _, it := range items {
		if it.Marked() {
			return nil, &RuleError{Msg: it.ID + " is awaiting approval: it cannot be taken"}
		}
	}
	return items, nil
}

func (c *Client) InProgress(ctx context.Context, who, project string) ([]Item, error) {
	l, err := label(project)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	out, err := c.read(ctx, who, "list", "-l", l, "--status", "in_progress", "--json", "--limit", "0", "--brief")
	if err != nil {
		return nil, fmt.Errorf("list the tasks in progress of %s: %w", project, err)
	}
	items, err := c.parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("list the tasks in progress of %s: %w", project, err)
	}
	return items, nil
}

type ScopedOptions struct {
	Goals    []api.Goal
	Project  string
	Tags     []string
	Kind     ListKind
	All      bool
	Approver string
	Done     bool
	// Actor is the agent caller whose held and approved tasks are in scope besides the goals (G7); "" for the goals only.
	Actor string
}

func scopedGoals(o ScopedOptions) ([]api.Goal, []string) {
	var goals []api.Goal
	projects := map[string]bool{}
	for _, p := range o.Goals {
		if o.Project != "" && p.Project != o.Project {
			continue
		}
		goals = append(goals, p)
		projects[p.Project] = true
	}
	var names []string
	for p := range projects {
		names = append(names, p)
	}
	slices.Sort(names)
	return goals, names
}

// ListScoped lists the items in scope of an agent caller (G7): those of its goals, and, when o.Actor is set, the tasks
// held by or awaiting the approval of o.Actor in any goal. For the tree forms the goals of those tasks come last, as context.
func (c *Client) ListScoped(ctx context.Context, who string, o ScopedOptions) ([]Item, error) {
	labels, err := tagLabels(o.Tags)
	if err != nil {
		return nil, err
	}
	goals, names := scopedGoals(o)
	var out []Item
	seen := map[string]bool{}
	add := func(items []Item, keep func(Item) bool) {
		for _, it := range items {
			if len(out) < ListLimit && !seen[it.ID] && keep(it) {
				seen[it.ID] = true
				out = append(out, it)
			}
		}
	}
	inScope := func(it Item) bool { return InScope(it.ID, goals) || it.ReachedBy(o.Actor) }
	var inProject []string
	if o.Project != "" {
		l, err := label(o.Project)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		inProject = []string{"-l", l}
	}
	if o.Kind == ListReady {
		var reads []read
		for _, g := range goals {
			reads = append(reads, read{"list ready tasks of " + g.ID, append([]string{"ready", "--parent", g.ID, "-t", taskType, "--json", "--limit", fmt.Sprint(ListLimit)}, labels...)})
		}
		if o.Actor != "" {
			// A ready task is open and not marked, so only an assignee can hold one.
			reads = append(reads, read{"list ready tasks of " + o.Actor, append(append([]string{"ready", "--assignee", o.Actor, "-t", taskType, "--json", "--limit", fmt.Sprint(ListLimit)}, labels...), inProject...)})
		}
		results, err := c.readEach(ctx, who, reads)
		if err != nil {
			return nil, err
		}
		for _, items := range results {
			add(items, func(Item) bool { return true })
		}
		return out, nil
	}
	if o.Kind == ListBlocked {
		var reads []read
		for _, name := range names {
			l, err := label(name)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
			}
			reads = append(reads, read{"list blocked tasks of " + name, append(append([]string{"blocked", "-l", l}, labels...), "--json")})
		}
		if o.Actor != "" {
			reads = append(reads, read{"list blocked tasks of " + o.Actor, append(append(append([]string{"blocked"}, inProject...), labels...), "--json")})
		}
		results, err := c.readEach(ctx, who, reads)
		if err != nil {
			return nil, err
		}
		for _, items := range results {
			add(items, func(it Item) bool { return (it.Type == taskType || it.Type == goalType) && inScope(it) })
		}
		return out, nil
	}
	// One read per project of the goals, then the actor's two: what it holds, and what awaits its approval.
	selectors := map[string][]string{}
	var order []string
	for _, name := range names {
		l, err := label(name)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		order = append(order, "list work of "+name)
		selectors[order[len(order)-1]] = []string{"-l", l}
	}
	if o.Actor != "" {
		order = append(order, "list work held by "+o.Actor)
		selectors[order[len(order)-1]] = append(slices.Clone(inProject), "--assignee", o.Actor)
		if o.Approver == "" || o.Approver == o.Actor {
			order = append(order, "list work awaiting approval of "+o.Actor)
			selectors[order[len(order)-1]] = append(slices.Clone(inProject), "-l", api.ApproverLabelPrefix+o.Actor)
		}
	}
	for _, what := range order {
		if len(out) >= ListLimit {
			break
		}
		args := append([]string{"list", "--json", "--limit", "0"}, selectors[what]...)
		if o.All {
			args = append(args, "--all")
		}
		args = append(args, labels...)
		for _, fl := range filterLabels(o.Approver, o.Done) {
			args = append(args, "-l", fl)
		}
		items, err := c.readItems(ctx, who, what, args)
		if err != nil {
			return nil, err
		}
		if o.Done {
			items = DropClosed(items)
		} else if !o.All {
			items = DropMarked(items)
		}
		if o.Approver != "" || o.Done {
			items = DropUnmarkedGoals(items)
		}
		add(items, inScope)
	}
	if o.Kind != ListOpen || o.Approver != "" || o.Done {
		return out, nil
	}
	for _, it := range slices.Clone(out) {
		if !it.ReachedBy(o.Actor) || it.Parent == "" || seen[it.Parent] {
			continue
		}
		seen[it.Parent] = true
		p, err := c.Show(ctx, who, it.Parent)
		if err != nil && !IsNotFound(err) {
			return nil, err
		}
		if err == nil && (p.Status != statusDone || o.All) && len(out) < ListLimit {
			out = append(out, p)
		}
	}
	return out, nil
}

// read is one bd read: args, and what it lists for an error message.
type read struct {
	what string
	args []string
}

func (c *Client) readEach(ctx context.Context, who string, reads []read) ([][]Item, error) {
	results := make([][]Item, len(reads))
	err := Each(ctx, len(reads), func(ctx context.Context, i int) error {
		items, err := c.readItems(ctx, who, reads[i].what, reads[i].args)
		results[i] = items
		return err
	})
	return results, err
}

func (c *Client) readItems(ctx context.Context, who, what string, args []string) ([]Item, error) {
	out, err := c.read(ctx, who, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	items, err := c.parseItems(out)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return items, nil
}

func (c *Client) Move(ctx context.Context, who, id, project string, before func(context.Context) error) error {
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
		return &RuleError{Msg: fmt.Sprintf("%s is a task of %s; move the goal", id, root.Parent)}
	}
	tree, err := c.walk(ctx, who, root)
	if err != nil {
		return err
	}
	if before != nil {
		if err := before(ctx); err != nil {
			return err
		}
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
