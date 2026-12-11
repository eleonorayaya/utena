package opencode

import (
	"context"
	neturl "net/url"
	"strings"
)

// LastReply is the text of the last assistant message of the most recently updated root session
// after its last user message: the final message of the agent's turn. It is empty when the turn
// has none.
func (c *Client) LastReply(ctx context.Context, port int) (string, error) {
	var sessions []Session
	if err := c.get(ctx, port, "/session", &sessions); err != nil {
		return "", err
	}
	var root *Session
	for i := range sessions {
		s := &sessions[i]
		if s.ParentID == "" && (root == nil || s.Time.Updated > root.Time.Updated) {
			root = s
		}
	}
	if root == nil {
		return "", nil
	}
	var messages []struct {
		Info struct {
			Role string `json:"role"`
		} `json:"info"`
		Parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"parts"`
	}
	if err := c.get(ctx, port, "/session/"+neturl.PathEscape(root.ID)+"/message", &messages); err != nil {
		return "", err
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Info.Role == "user" {
			return "", nil
		}
		if messages[i].Info.Role != "assistant" {
			continue
		}
		var texts []string
		for _, part := range messages[i].Parts {
			if part.Type == "text" && strings.TrimSpace(part.Text) != "" {
				texts = append(texts, part.Text)
			}
		}
		if len(texts) > 0 {
			return strings.TrimSpace(strings.Join(texts, "\n\n")), nil
		}
	}
	return "", nil
}
