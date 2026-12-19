package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	CallerHeader  = "Utena-Agent"
	UserHeader    = "Utena-User"
	TokenHeader   = "Utena-Agent-Token"
	WorkListLimit = 100
)

var callerPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func CallerPattern() *regexp.Regexp { return callerPattern }

func ValidateText(what, text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%s must not be empty", what)
	}
	if strings.ContainsAny(text, "\r\n") {
		return fmt.Errorf("%s must be a single line", what)
	}
	return nil
}

// MaxBodyBytes is the longest description or acceptance text.
const MaxBodyBytes = 8000

// ValidateBody checks a description or acceptance text: several lines, up to MaxBodyBytes, a first line
// that is not empty, and no control character other than a line break or a tab.
func ValidateBody(what, text string) error {
	first, _, _ := strings.Cut(text, "\n")
	if strings.TrimSpace(first) == "" {
		return fmt.Errorf("%s must not be empty, and its first line must not be empty", what)
	}
	if len(text) > MaxBodyBytes {
		return fmt.Errorf("%s must be at most %d bytes", what, MaxBodyBytes)
	}
	if !utf8.ValidString(text) || strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
		return fmt.Errorf("%s must be text with no control character other than a line break or a tab", what)
	}
	return nil
}

// NoteLines is the notes of an item as the lines work show numbers: note 1 is the first.
// An item with no notes has none.
func NoteLines(notes string) []string {
	notes = strings.TrimRight(notes, "\n")
	if notes == "" {
		return nil
	}
	return strings.Split(notes, "\n")
}

type WorkItem struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Type        string     `json:"type"`
	Status      string     `json:"status"`
	Assignee    string     `json:"assignee,omitempty"`
	Projects    []string   `json:"projects"`
	Tags        []string   `json:"tags"`
	Parent      string     `json:"parent,omitempty"`
	After       []string   `json:"after"`
	Description string     `json:"description,omitempty"`
	Acceptance  string     `json:"acceptance,omitempty"`
	Notes       string     `json:"notes,omitempty"`
	CloseReason string     `json:"close_reason,omitempty"`
	Creator     string     `json:"creator,omitempty"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
	AwaitType   string     `json:"await_type,omitempty"`
	AwaitID     string     `json:"await_id,omitempty"`
	// Approver is the effective approver: the label, "none", or for an old item its creator (ApproverDefault).
	Approver        string `json:"approver,omitempty"`
	ApproverDefault bool   `json:"approver_default,omitempty"`
	Done            bool   `json:"done,omitempty"`
	// TasksClosed marks an open goal that has tasks, all of them closed.
	TasksClosed bool     `json:"tasks_closed,omitempty"`
	Links       []string `json:"links,omitempty"`
}

func ValidateFeedback(what, text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%s must not be empty", what)
	}
	if strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
		return fmt.Errorf("%s must not contain control characters other than a line break or a tab", what)
	}
	return nil
}

type NewWorkRequest struct {
	Title   string   `json:"title"`
	Project string   `json:"project,omitempty"`
	Parent  string   `json:"parent,omitempty"`
	After   []string `json:"after,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	// Approver is "" (the caller), none, me, person:NAME or WS.NAME.
	Approver string   `json:"approver,omitempty"`
	Links    []string `json:"links,omitempty"`
	// Description and Acceptance are optional texts of several lines, see ValidateBody.
	Description string `json:"description,omitempty"`
	Acceptance  string `json:"acceptance,omitempty"`
}

// WorkTextRequest is POST /work/ID/text: each field that is set replaces that text.
type WorkTextRequest struct {
	Description *string `json:"description,omitempty"`
	Acceptance  *string `json:"acceptance,omitempty"`
}

type WorkWaitRequest struct {
	Text string `json:"text"`
	Link string `json:"link,omitempty"`
}

type WorkIDResponse struct {
	ID string `json:"id"`
}

type WorkQuery struct {
	Project string
	Tags    []string
	Ready   bool
	Blocked bool
	Mine    bool
	All     bool
	// Assignee, Approver and Creator are me, person:NAME or WS.NAME; the server resolves me.
	Assignee string
	Approver string
	Creator  string
	Done     bool
}

type WorkFeedbackRequest struct {
	Reason string `json:"reason,omitempty"`
}

type WorkListResponse struct {
	Items     []WorkItem `json:"items"`
	NoGoals   bool       `json:"no_goals,omitempty"`
	WaitingOn []WorkItem `json:"waiting_on"`
	// ToApprove is filled by a client, not the server: the items marked done that name the caller approver.
	ToApprove []WorkItem `json:"-"`
	// ClosedTasks is filled by a client, not the server: the closed tasks of goals that list no open task, so a
	// goal whose tasks are all closed can be told from one with no tasks.
	ClosedTasks []WorkItem `json:"-"`
}

type WorkShowResponse struct {
	Item      WorkItem   `json:"item"`
	Tasks     []WorkItem `json:"tasks"`
	WaitingOn []WorkItem `json:"waiting_on"`
}

// Link relations of a LinkedItem.
const (
	LinkGoal   = "goal"
	LinkParent = "parent"
	LinkAfter  = "after"
)

// MaxLinked is how many linked items work brief carries; the rest come back as LinkedMore ids.
const MaxLinked = 12

// LinkedItem is an item that work brief follows: an ancestor of the item or one of its after items.
// Unreadable is set when the item could not be read; then only Item.ID is set.
type LinkedItem struct {
	Relation   string     `json:"relation"`
	Item       WorkItem   `json:"item"`
	Artifacts  []Artifact `json:"artifacts"`
	Unreadable bool       `json:"unreadable,omitempty"`
}

// WorkBriefResponse is GET /work/ID/brief.
type WorkBriefResponse struct {
	Item       WorkItem     `json:"item"`
	Linked     []LinkedItem `json:"linked"`
	LinkedMore []string     `json:"linked_more,omitempty"`
}

type WorkUnassignRequest struct {
	Reason string `json:"reason,omitempty"`
}

type WorkNoteRequest struct {
	Text string `json:"text"`
}

type WorkTagsRequest struct {
	Tags []string `json:"tags"`
}

type WorkTitleRequest struct {
	Title string `json:"title"`
}

type WorkAfterRequest struct {
	After []string `json:"after"`
}

type WorkCloseRequest struct {
	Reason string `json:"reason,omitempty"`
	Force  bool   `json:"force,omitempty"`
}

type WorkCancelRequest struct {
	Reason string `json:"reason,omitempty"`
}

type WorkMoveRequest struct {
	Project string `json:"project"`
}

type WorkAssignRequest struct {
	Workspace string `json:"workspace,omitempty"`
	Agent     string `json:"agent,omitempty"`
	Person    string `json:"person,omitempty"`
}

type WorkTakeResponse struct {
	Items []WorkItem `json:"items"`
}

type ClaimsResponse struct {
	Held         map[string][]string `json:"held"`
	ReadyToMerge []string            `json:"ready_to_merge"`
}

type StuckRequest struct {
	Message string `json:"message"`
}

type StuckResponse struct {
	Tagged []string `json:"tagged"`
}

// As is a copy of the client that acts as the agent. A token that is not empty goes with it.
func (c *Client) As(workspace, agent, token string) *Client {
	cp := *c
	cp.caller = workspace + "." + agent
	cp.callerToken = token
	return &cp
}

func workItemPath(id string) string { return "/work/" + url.PathEscape(id) }

func (c *Client) NewWork(ctx context.Context, req NewWorkRequest) (string, error) {
	var out WorkIDResponse
	err := c.do(ctx, http.MethodPost, "/work", req, &out)
	return out.ID, err
}

func (c *Client) WaitWork(ctx context.Context, id string, req WorkWaitRequest) (string, error) {
	var out WorkIDResponse
	err := c.do(ctx, http.MethodPost, workItemPath(id)+"/waits", req, &out)
	return out.ID, err
}

func (c *Client) ListWork(ctx context.Context, q WorkQuery) (WorkListResponse, error) {
	v := url.Values{}
	if q.Project != "" {
		v.Set("project", q.Project)
	}
	for _, t := range q.Tags {
		v.Add("tag", t)
	}
	for name, on := range map[string]bool{"ready": q.Ready, "blocked": q.Blocked, "mine": q.Mine, "all": q.All} {
		if on {
			v.Set(name, "true")
		}
	}
	for name, val := range map[string]string{"assignee": q.Assignee, "approver": q.Approver, "creator": q.Creator} {
		if val != "" {
			v.Set(name, val)
		}
	}
	if q.Done {
		v.Set("done", "1")
	}
	path := "/work"
	if len(v) > 0 {
		path += "?" + v.Encode()
	}
	var out WorkListResponse
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *Client) ShowWork(ctx context.Context, id string) (WorkShowResponse, error) {
	var out WorkShowResponse
	err := c.do(ctx, http.MethodGet, workItemPath(id), nil, &out)
	return out, err
}

func (c *Client) BriefWork(ctx context.Context, id string) (WorkBriefResponse, error) {
	var out WorkBriefResponse
	err := c.do(ctx, http.MethodGet, workItemPath(id)+"/brief", nil, &out)
	return out, err
}

func (c *Client) AddWorkNote(ctx context.Context, id, text string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/notes", WorkNoteRequest{Text: text}, nil)
}

func (c *Client) AddWorkTags(ctx context.Context, id string, tags []string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/tags", WorkTagsRequest{Tags: tags}, nil)
}

func workNotePath(id string, n int) string {
	return workItemPath(id) + "/notes/" + strconv.Itoa(n)
}

// EditWorkNote replaces note n of an item (numbered as work show numbers them).
func (c *Client) EditWorkNote(ctx context.Context, id string, n int, text string) error {
	return c.do(ctx, http.MethodPut, workNotePath(id, n), WorkNoteRequest{Text: text}, nil)
}

func (c *Client) RemoveWorkNote(ctx context.Context, id string, n int) error {
	return c.do(ctx, http.MethodDelete, workNotePath(id, n), nil, nil)
}

func (c *Client) RemoveWorkTag(ctx context.Context, id, tag string) error {
	return c.do(ctx, http.MethodDelete, workItemPath(id)+"/tags/"+url.PathEscape(tag), nil, nil)
}

func (c *Client) RetitleWork(ctx context.Context, id, title string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/title", WorkTitleRequest{Title: title}, nil)
}

func (c *Client) SetWorkText(ctx context.Context, id string, req WorkTextRequest) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/text", req, nil)
}

func (c *Client) AddWorkAfter(ctx context.Context, id string, deps []string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/after", WorkAfterRequest{After: deps}, nil)
}

func (c *Client) RemoveWorkAfter(ctx context.Context, id, dep string) error {
	return c.do(ctx, http.MethodDelete, workItemPath(id)+"/after/"+url.PathEscape(dep), nil, nil)
}

func (c *Client) CloseWork(ctx context.Context, id, reason string, force bool) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/close", WorkCloseRequest{Reason: reason, Force: force}, nil)
}

func (c *Client) CancelWork(ctx context.Context, id, reason string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/cancel", WorkCancelRequest{Reason: reason}, nil)
}

func (c *Client) DoneWork(ctx context.Context, id, reason string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/done", WorkFeedbackRequest{Reason: reason}, nil)
}

func (c *Client) ApproveWork(ctx context.Context, id, reason string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/approve", WorkFeedbackRequest{Reason: reason}, nil)
}

func (c *Client) SendBackWork(ctx context.Context, id, reason string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/send-back", WorkFeedbackRequest{Reason: reason}, nil)
}

func (c *Client) MoveWork(ctx context.Context, id, project string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/move", WorkMoveRequest{Project: project}, nil)
}

func (c *Client) AssignWork(ctx context.Context, id, workspace, agent string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/assign", WorkAssignRequest{Workspace: workspace, Agent: agent}, nil)
}

func (c *Client) AssignWorkToPerson(ctx context.Context, id, person string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/assign", WorkAssignRequest{Person: person}, nil)
}

func (c *Client) TakeWork(ctx context.Context, id string) (WorkItem, error) {
	var out WorkTakeResponse
	if err := c.do(ctx, http.MethodPost, workItemPath(id)+"/take", nil, &out); err != nil {
		return WorkItem{}, err
	}
	if len(out.Items) != 1 {
		return WorkItem{}, fmt.Errorf("the utena server answered with %d items, not one", len(out.Items))
	}
	return out.Items[0], nil
}

func (c *Client) TakeNextWork(ctx context.Context) ([]WorkItem, error) {
	var out WorkTakeResponse
	err := c.do(ctx, http.MethodPost, "/work/take", nil, &out)
	return out.Items, err
}

func (c *Client) ReleaseWork(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/release", nil, nil)
}

func (c *Client) UnassignWork(ctx context.Context, id, reason string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/unassign", WorkUnassignRequest{Reason: reason}, nil)
}

func (c *Client) WorkspaceClaims(ctx context.Context, workspace string) (ClaimsResponse, error) {
	var out ClaimsResponse
	err := c.do(ctx, http.MethodGet, workspacePath(workspace)+"/claims", nil, &out)
	return out, err
}

func (c *Client) ReleaseWorkspace(ctx context.Context, workspace string) error {
	return c.do(ctx, http.MethodPost, workspacePath(workspace)+"/release", nil, nil)
}

func (c *Client) ReleaseAgent(ctx context.Context, workspace, agent string) error {
	return c.do(ctx, http.MethodPost, workspacePath(workspace)+"/agents/"+url.PathEscape(agent)+"/release", nil, nil)
}

func (c *Client) MarkStuck(ctx context.Context, workspace, agent, message string) ([]string, error) {
	var out StuckResponse
	err := c.do(ctx, http.MethodPost, workspacePath(workspace)+"/agents/"+url.PathEscape(agent)+"/stuck", StuckRequest{Message: message}, &out)
	return out.Tagged, err
}
