package work

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
)

const (
	actor        = "owner"
	personPrefix = "person:"
	taskType     = "task"
	goalType     = "epic"
	statusDone   = "closed"
	statusOpen   = "open"

	statusInProgress = "in_progress"
)

type Runner interface {
	Run(ctx context.Context, actor string, args []string) ([]byte, error)
}

type Client struct {
	bd      Runner
	timeout time.Duration
	alias   string
	names   func(subject string) string
	goalID  func(ctx context.Context, project string) (string, error)
}

// WithGoalIDs makes NewGoal create each goal under the id that next returns for its project
// (PREFIX-N). bd never chooses a goal's id, so NewGoal fails on a client without it.
func (c *Client) WithGoalIDs(next func(ctx context.Context, project string) (string, error)) *Client {
	c.goalID = next
	return c
}

// WithOwnerAlias makes the client read the stored actor "owner" (an assignee or a creator) as
// actor, the person the one-time hand-over named. What bd holds is not rewritten.
func (c *Client) WithOwnerAlias(actor string) *Client {
	c.alias = actor
	return c
}

// OwnerAlias is the actor that "owner" reads as, or "" when no hand-over has run.
func (c *Client) OwnerAlias() string { return c.alias }

// WithNames makes the client read a stored person:UUID (an assignee or a creator) as person:NAME
// when lookup knows the name of that login subject. What bd holds is not rewritten.
func (c *Client) WithNames(lookup func(subject string) string) *Client {
	c.names = lookup
	return c
}

var storedUUID = regexp.MustCompile("^person:([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$")

// Name is the name that a stored actor reads as: the owner alias, or the person a stored
// person:UUID belongs to. It is the stored value when neither applies.
func (c *Client) Name(stored string) string {
	if stored == actor && c.alias != "" {
		return c.alias
	}
	if c.names != nil {
		if m := storedUUID.FindStringSubmatch(stored); m != nil {
			if name := c.names(m[1]); name != "" {
				return personPrefix + name
			}
		}
	}
	return stored
}

func (c *Client) parseItems(out []byte) ([]Item, error) {
	items, err := parseItems(out)
	if err != nil || (c.alias == "" && c.names == nil) {
		return items, err
	}
	for i := range items {
		if read := c.Name(items[i].Assignee); read != items[i].Assignee {
			items[i].StoredAssignee, items[i].Assignee = items[i].Assignee, read
		}
		items[i].Creator = c.Name(items[i].Creator)
	}
	return items, nil
}

func NewClient(r Runner, timeout time.Duration) *Client {
	return &Client{bd: r, timeout: timeout}
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	return c.read(ctx, actor, args...)
}

func (c *Client) read(ctx context.Context, who string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.bd.Run(ctx, who, append(args, "--readonly"))
}

func (c *Client) write(ctx context.Context, who string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.bd.Run(ctx, who, args)
}

func label(project string) (string, error) {
	if err := api.ValidateProjectName(project); err != nil {
		return "", err
	}
	return "project:" + project, nil
}

type Tally struct {
	Open    int
	Ready   int
	Blocked int
}

func (c *Client) Tally(ctx context.Context, projects []string) ([]Tally, error) {
	labels := make([]string, len(projects))
	for i, p := range projects {
		l, err := label(p)
		if err != nil {
			return nil, err
		}
		labels[i] = l
	}
	out := make([]Tally, len(projects))
	err := Each(ctx, 3*len(projects), func(ctx context.Context, i int) error {
		p := i / 3
		var err error
		switch i % 3 {
		case 0:
			out[p].Open, err = c.countOpen(ctx, projects[p], labels[p])
		case 1:
			out[p].Ready, err = c.countReady(ctx, projects[p], labels[p])
		default:
			out[p].Blocked, err = c.countBlocked(ctx, projects[p], labels[p])
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) countOpen(ctx context.Context, project, l string) (int, error) {
	out, err := c.run(ctx, "count", "-l", l, "-t", taskType, "--by-status", "--json")
	if err != nil {
		return 0, fmt.Errorf("count open tasks of %s: %w", project, err)
	}
	open, err := openFrom(out)
	if err != nil {
		return 0, fmt.Errorf("count open tasks of %s: %w", project, err)
	}
	return open, nil
}

func (c *Client) countReady(ctx context.Context, project, l string) (int, error) {
	out, err := c.run(ctx, "ready", "-l", l, "-t", taskType, "--json", "--limit", "0", "--brief")
	if err != nil {
		return 0, fmt.Errorf("list ready tasks of %s: %w", project, err)
	}
	items, err := itemsOf(out)
	if err != nil {
		return 0, fmt.Errorf("list ready tasks of %s: %w", project, err)
	}
	return len(items), nil
}

func (c *Client) countBlocked(ctx context.Context, project, l string) (int, error) {
	out, err := c.run(ctx, "blocked", "-l", l, "--json")
	if err != nil {
		return 0, fmt.Errorf("list blocked tasks of %s: %w", project, err)
	}
	items, err := itemsOf(out)
	if err != nil {
		return 0, fmt.Errorf("list blocked tasks of %s: %w", project, err)
	}
	blocked := 0
	for _, it := range items {
		if it.IssueType == taskType {
			blocked++
		}
	}
	return blocked, nil
}

func (c *Client) LiveItems(ctx context.Context, project string) (int, error) {
	l, err := label(project)
	if err != nil {
		return 0, err
	}
	out, err := c.run(ctx, "count", "-l", l, "--by-status", "--json")
	if err != nil {
		return 0, fmt.Errorf("count the items of %s: %w", project, err)
	}
	n, err := openFrom(out)
	if err != nil {
		return 0, fmt.Errorf("count the items of %s: %w", project, err)
	}
	return n, nil
}

func openFrom(out []byte) (int, error) {
	var reply struct {
		Groups *[]struct {
			Count int    `json:"count"`
			Group string `json:"group"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(out, &reply); err != nil || reply.Groups == nil {
		return 0, errors.New("bd printed output that is not a count by status")
	}
	open := 0
	for _, g := range *reply.Groups {
		if g.Count < 0 {
			return 0, errors.New("bd printed a negative count")
		}
		if g.Group != statusDone {
			open += g.Count
		}
	}
	return open, nil
}

type item struct {
	IssueType string `json:"issue_type"`
}

func itemsOf(out []byte) ([]item, error) {
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, errors.New("bd printed output that is not a list of items")
	}
	var list []item
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return nil, errors.New("bd printed output that is not a list of items")
	}
	return list, nil
}
