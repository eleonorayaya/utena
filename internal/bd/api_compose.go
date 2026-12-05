package bd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

const (
	claimCandidates = 5
	claimRounds     = 3
	blockingChunk   = 40
	blockedDepth    = 8
	blockedStatuses = "open,in_progress,blocked"
)

func (a *API) claimReady(ctx context.Context, who string, c *call) ([]byte, error) {
	q := url.Values{"limit": {intString(claimCandidates)}}
	if v := c.str("type"); v != "" {
		q.Set("type", v)
	}
	if v := c.str("parent"); v != "" {
		q.Set("parent", v)
	}
	for _, l := range labelValues(c) {
		q.Add("label", l)
	}
	c.has("claim")
	c.has("json")
	c.has("limit")
	if err := c.check(0); err != nil {
		return nil, err
	}
	for range claimRounds {
		body, err := a.get(ctx, "/ready", q, "")
		if err != nil {
			return nil, err
		}
		var reply struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if err := json.Unmarshal(body, &reply); err != nil {
			return nil, a.unavailable("answered a ready list with something that is not a list")
		}
		if len(reply.Items) == 0 {
			return []byte("[]"), nil
		}
		for _, cand := range reply.Items {
			_, err := a.send(ctx, http.MethodPost, issuePath(cand.ID)+":claim", object{"actor": who}, cand.ID)
			if err != nil {
				if lostRace(err) {
					continue
				}
				return nil, err
			}
			full, err := a.get(ctx, issuePath(cand.ID), nil, cand.ID)
			if err != nil {
				return nil, err
			}
			return json.Marshal([]json.RawMessage{full})
		}
	}
	return nil, &ExitError{Status: 1, Stderr: "every ready task was claimed by someone else while claiming; try again"}
}

func lostRace(err error) bool {
	var exitErr *ExitError
	return errors.As(err, &exitErr) && (exitErr.Code == alreadyClaimed || exitErr.Code == notFound)
}

type blocking struct {
	ID        string   `json:"id"`
	BlockedBy []string `json:"blocked_by"`
	Parent    string   `json:"parent"`
}

func (a *API) blocking(ctx context.Context, ids []string, into map[string]blocking) error {
	for start := 0; start < len(ids); start += blockingChunk {
		end := min(start+blockingChunk, len(ids))
		q := url.Values{}
		for _, id := range ids[start:end] {
			q.Add("issue_id", id)
		}
		body, err := a.get(ctx, "/dependencies/blocking", q, "")
		if err != nil {
			return err
		}
		var reply struct {
			Items []blocking `json:"items"`
		}
		if err := json.Unmarshal(body, &reply); err != nil {
			return a.unavailable("answered a blocking list with something that is not a list")
		}
		for _, b := range reply.Items {
			into[b.ID] = b
		}
	}
	return nil
}

func (a *API) blocked(ctx context.Context, c *call) ([]byte, error) {
	q := url.Values{"limit": {"0"}, "status": {blockedStatuses}}
	for _, l := range labelValues(c) {
		q.Add("label", l)
	}
	c.has("json")
	c.has("readonly")
	if err := c.check(0); err != nil {
		return nil, err
	}
	body, err := a.get(ctx, "/issues", q, "")
	if err != nil {
		return nil, err
	}
	var reply struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, a.unavailable("answered a list with something that is not a list")
	}
	ids := make([]string, len(reply.Items))
	for i, raw := range reply.Items {
		var it struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &it); err != nil || it.ID == "" {
			return nil, a.unavailable("answered an item with no id")
		}
		ids[i] = it.ID
	}
	known := map[string]blocking{}
	want := ids
	for range blockedDepth {
		if len(want) == 0 {
			break
		}
		if err := a.blocking(ctx, want, known); err != nil {
			return nil, err
		}
		var next []string
		for _, id := range want {
			if parent := known[id].Parent; parent != "" {
				if _, seen := known[parent]; !seen && !containsID(next, parent) {
					next = append(next, parent)
				}
			}
		}
		want = next
	}
	blockedID := func(id string) bool {
		for range blockedDepth + 1 {
			b, ok := known[id]
			if !ok {
				return false
			}
			if len(b.BlockedBy) > 0 {
				return true
			}
			if b.Parent == "" {
				return false
			}
			id = b.Parent
		}
		return false
	}
	out := []json.RawMessage{}
	for i, raw := range reply.Items {
		if blockedID(ids[i]) {
			out = append(out, raw)
		}
	}
	return json.Marshal(out)
}

func containsID(ids []string, id string) bool {
	for _, have := range ids {
		if have == id {
			return true
		}
	}
	return false
}

func (a *API) gateCreate(ctx context.Context, who string, c *call) ([]byte, error) {
	kind, blocks, title, link := c.str("type"), c.str("blocks"), c.str("title"), c.str("await-id")
	c.has("json")
	if err := c.check(1); err != nil || c.pos[0] != "create" || kind == "" || blocks == "" || title == "" {
		return nil, refused(strings.Fields(c.text))
	}
	meta := object{"await_type": kind, "creator": who}
	if link != "" {
		meta["await_id"] = link
	}
	body := object{"actor": who, "items": []object{
		{"kind": "create", "create": object{"key": "g", "title": title, "issue_type": "gate", "priority": createPriority, "metadata": meta}},
		{"kind": "dep_add", "dep_add": object{"source": object{"id": blocks}, "target": object{"key": "g"}, "type": "blocks"}},
	}}
	out, err := a.send(ctx, http.MethodPost, "/issues:batchApply", body, "")
	if err != nil {
		return nil, err
	}
	var reply struct {
		Keys map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(out, &reply); err != nil || reply.Keys["g"] == "" {
		return nil, a.unavailable("answered a gate with no id")
	}
	return a.get(ctx, issuePath(reply.Keys["g"]), nil, reply.Keys["g"])
}
