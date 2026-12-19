package bd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const createPriority = 2

var briefDropped = []string{"notes", "description", "design", "acceptance_criteria"}

type object = map[string]any

func (a *API) dispatch(ctx context.Context, who string, c *call) ([]byte, error) {
	switch c.sub {
	case "list":
		return a.list(ctx, c)
	case "ready":
		if c.has("claim") {
			return a.claimReady(ctx, who, c)
		}
		return a.ready(ctx, c)
	case "children":
		return a.children(ctx, c)
	case "show":
		return a.show(ctx, c)
	case "count":
		return a.count(ctx, c)
	case "blocked":
		return a.blocked(ctx, c)
	case "create":
		return a.create(ctx, who, c)
	case "gate":
		return a.gateCreate(ctx, who, c)
	case "note":
		return a.note(ctx, who, c)
	case "label":
		return a.label(ctx, who, c)
	case "update":
		return a.update(ctx, who, c)
	case "unclaim":
		return a.unclaim(ctx, who, c)
	case "dep":
		return a.dep(ctx, who, c)
	case "close":
		return a.closeIssue(ctx, who, c)
	}
	return nil, c.refuse()
}

func labelValues(c *call) []string {
	var out []string
	for _, v := range c.values("label") {
		out = append(out, splitList(v)...)
	}
	return out
}

func (a *API) list(ctx context.Context, c *call) ([]byte, error) {
	q := url.Values{}
	if limit := c.str("limit"); limit != "" {
		q.Set("limit", limit)
	}
	switch {
	case c.has("all"):
		q.Set("status", "all")
	case c.str("status") != "":
		q.Set("status", c.str("status"))
	}
	for _, l := range labelValues(c) {
		q.Add("label", l)
	}
	if v := c.str("assignee"); v != "" {
		q.Set("assignee", v)
	}
	if c.has("include-gates") {
		q.Set("include_gates", "true")
	}
	brief := c.has("brief")
	c.accept("json", "readonly")
	if err := c.check(0); err != nil {
		return nil, err
	}
	body, err := a.get(ctx, "/issues", q, "")
	if err != nil {
		return nil, err
	}
	return itemsOut(body, brief)
}

func (a *API) ready(ctx context.Context, c *call) ([]byte, error) {
	q := url.Values{}
	if limit := c.str("limit"); limit != "" {
		q.Set("limit", limit)
	}
	if v := c.str("type"); v != "" {
		q.Set("type", v)
	}
	if v := c.str("parent"); v != "" {
		q.Set("parent", v)
	}
	for _, l := range labelValues(c) {
		q.Add("label", l)
	}
	brief := c.has("brief")
	c.accept("json", "readonly")
	if err := c.check(0); err != nil {
		return nil, err
	}
	body, err := a.get(ctx, "/ready", q, "")
	if err != nil {
		return nil, err
	}
	return itemsOut(body, brief)
}

func (a *API) children(ctx context.Context, c *call) ([]byte, error) {
	c.accept("json", "readonly")
	if err := c.check(1); err != nil {
		return nil, err
	}
	body, err := a.get(ctx, "/issues", url.Values{"parent": {c.pos[0]}, "limit": {"0"}, "status": {"all"}}, c.pos[0])
	if err != nil {
		return nil, err
	}
	return itemsOut(body, false)
}

func (a *API) show(ctx context.Context, c *call) ([]byte, error) {
	c.accept("json", "readonly")
	if len(c.pos) == 0 {
		return nil, c.refuse()
	}
	if err := c.check(len(c.pos)); err != nil {
		return nil, err
	}
	var found []json.RawMessage
	for _, id := range c.pos {
		body, err := a.get(ctx, issuePath(id), nil, id)
		if err != nil {
			var exitErr *ExitError
			if errors.As(err, &exitErr) && len(c.pos) > 1 && exitErr.Code == notFound {
				continue
			}
			return nil, err
		}
		found = append(found, json.RawMessage(body))
	}
	if len(found) == 0 {
		return nil, &ExitError{Status: 1, Stderr: "no issue found matching " + strings.Join(c.pos, " ")}
	}
	return json.Marshal(found)
}

func (a *API) count(ctx context.Context, c *call) ([]byte, error) {
	q := url.Values{"group_by": {"status"}}
	for _, l := range labelValues(c) {
		q.Add("label", l)
	}
	if v := c.str("type"); v != "" {
		q.Set("type", v)
	}
	if !c.has("by-status") {
		return nil, c.refuse()
	}
	c.accept("json", "readonly")
	if err := c.check(0); err != nil {
		return nil, err
	}
	body, err := a.get(ctx, "/issues:count", q, "")
	if err != nil {
		return nil, err
	}
	var reply struct {
		Groups map[string]int `json:"groups"`
		Total  int            `json:"total"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, a.unavailable("answered a count with something that is not a count")
	}
	type group struct {
		Count int    `json:"count"`
		Group string `json:"group"`
	}
	groups := make([]group, 0, len(reply.Groups))
	for name, n := range reply.Groups {
		groups = append(groups, group{Count: n, Group: name})
	}
	slices.SortFunc(groups, func(a, b group) int { return strings.Compare(a.Group, b.Group) })
	return json.Marshal(struct {
		Groups        []group `json:"groups"`
		SchemaVersion int     `json:"schema_version"`
		Total         int     `json:"total"`
	}{groups, 1, reply.Total})
}

func (a *API) create(ctx context.Context, who string, c *call) ([]byte, error) {
	title, kind, parent, id := c.str("title"), c.str("type"), c.str("parent"), c.str("id")
	labels := labelValues(c)
	var deps []object
	for _, v := range c.values("deps") {
		for _, id := range splitList(v) {
			deps = append(deps, object{"target_id": id, "type": "blocks"})
		}
	}
	c.has("silent")
	meta := object{}
	if raw := c.str("metadata"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &meta); err != nil || meta == nil {
			return nil, c.refuse()
		}
	}
	meta["creator"] = who
	description, acceptance := c.str("description"), c.str("acceptance")
	if title == "" || kind == "" {
		return nil, c.refuse()
	}
	if err := c.check(0); err != nil {
		return nil, err
	}
	body := object{"title": title, "issue_type": kind, "priority": createPriority, "actor": who, "metadata": meta}
	if len(labels) > 0 {
		body["labels"] = labels
	}
	if parent != "" {
		body["parent_id"] = parent
	}
	if id != "" {
		body["id"] = id
		body["force_id_prefix"] = true
	}
	if len(deps) > 0 {
		body["dependencies"] = deps
	}
	if description != "" {
		body["description"] = description
	}
	if acceptance != "" {
		body["acceptance_criteria"] = acceptance
	}
	out, err := a.send(ctx, http.MethodPost, "/issues", body, "")
	if err != nil {
		return nil, err
	}
	made, err := idOf(out)
	if err != nil {
		return nil, a.unavailable("answered a create with no id")
	}
	return []byte(made + "\n"), nil
}

func idOf(body []byte) (string, error) {
	var reply struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &reply); err != nil || reply.ID == "" {
		return "", errors.New("no id")
	}
	return reply.ID, nil
}

func (a *API) patch(ctx context.Context, who, id string, patch object) error {
	_, err := a.send(ctx, http.MethodPatch, issuePath(id), object{"actor": who, "patch": patch}, id)
	return err
}

func (a *API) note(ctx context.Context, who string, c *call) ([]byte, error) {
	if err := c.check(2); err != nil {
		return nil, err
	}
	return nil, a.patch(ctx, who, c.pos[0], object{"append_notes": c.pos[1]})
}

func (a *API) label(ctx context.Context, who string, c *call) ([]byte, error) {
	if err := c.check(3); err != nil {
		return nil, err
	}
	key := ""
	switch c.pos[0] {
	case "add":
		key = "add_labels"
	case "remove":
		key = "remove_labels"
	default:
		return nil, c.refuse()
	}
	return nil, a.patch(ctx, who, c.pos[1], object{key: splitList(c.pos[2])})
}

func (a *API) update(ctx context.Context, who string, c *call) ([]byte, error) {
	title, claim, metadata, assign := c.str("title"), c.has("claim"), c.str("metadata"), c.has("assignee")
	assignee, setNotes, notes := c.str("assignee"), c.has("notes"), c.str("notes")
	description, acceptance := c.str("description"), c.str("acceptance")
	if err := c.check(1); err != nil {
		return nil, err
	}
	id := c.pos[0]
	texts := description != "" || acceptance != ""
	chosen := 0
	for _, set := range []bool{claim, title != "", metadata != "", assign, setNotes, texts} {
		if set {
			chosen++
		}
	}
	if chosen != 1 {
		return nil, c.refuse()
	}
	switch {
	case claim:
		_, err := a.send(ctx, http.MethodPost, issuePath(id)+":claim", object{"actor": who}, id)
		return nil, err
	case title != "":
		return nil, a.patch(ctx, who, id, object{"title": title})
	case assign:
		return nil, a.patch(ctx, who, id, object{"assignee": assignee})
	case setNotes:
		return nil, a.patch(ctx, who, id, object{"notes": notes})
	case texts:
		patch := object{}
		if description != "" {
			patch["description"] = description
		}
		if acceptance != "" {
			patch["acceptance_criteria"] = acceptance
		}
		return nil, a.patch(ctx, who, id, patch)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(metadata), &fields); err != nil || fields == nil {
		return nil, c.refuse()
	}
	return nil, a.patch(ctx, who, id, object{"metadata": object{"merge": fields}})
}

func (a *API) unclaim(ctx context.Context, who string, c *call) ([]byte, error) {
	if err := c.check(1); err != nil {
		return nil, err
	}
	_, err := a.send(ctx, http.MethodPost, issuePath(c.pos[0])+":release", object{"actor": who}, c.pos[0])
	return nil, err
}

func (a *API) dep(ctx context.Context, who string, c *call) ([]byte, error) {
	if err := c.check(3); err != nil {
		return nil, err
	}
	id, other := c.pos[1], c.pos[2]
	switch c.pos[0] {
	case "add":
		_, err := a.send(ctx, http.MethodPost, "/dependencies:add", object{"actor": who, "edges": []object{{"issue_id": id, "depends_on_id": other, "type": "blocks"}}}, "")
		return nil, err
	case "rm":
		_, err := a.send(ctx, http.MethodPost, "/dependencies:remove", object{"actor": who, "issue_id": id, "depends_on_id": other}, "")
		return nil, err
	}
	return nil, c.refuse()
}

func (a *API) closeIssue(ctx context.Context, who string, c *call) ([]byte, error) {
	reason, force := c.str("reason"), c.has("force")
	if err := c.check(1); err != nil {
		return nil, err
	}
	body := object{"actor": who}
	if reason != "" {
		body["reason"] = reason
	}
	if force {
		body["force"] = true
	}
	_, err := a.send(ctx, http.MethodPost, issuePath(c.pos[0])+":close", body, c.pos[0])
	return nil, err
}

func itemsOut(body []byte, brief bool) ([]byte, error) {
	var reply struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("the work service answered a list with something that is not a list: %w", err)
	}
	if reply.Items == nil {
		reply.Items = []json.RawMessage{}
	}
	if brief {
		for i, raw := range reply.Items {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				return nil, fmt.Errorf("the work service answered an item that is not an object: %w", err)
			}
			for _, name := range briefDropped {
				delete(fields, name)
			}
			stripped, err := json.Marshal(fields)
			if err != nil {
				return nil, err
			}
			reply.Items[i] = stripped
		}
	}
	return json.Marshal(reply.Items)
}
