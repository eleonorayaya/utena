package workspace

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"strings"
)

var notAlnum = regexp.MustCompile("[^A-Za-z0-9]")

// withReply adds the final message of the agent's turn to a turn that ended done or idle. A reply
// that can't be read leaves the turn as it is: the state and exit code of the turn do not depend on it.
func (s *Service) withReply(parent context.Context, server, ws, name string, turn Turn, err error) (Turn, error) {
	if err != nil || (turn.State != "done" && turn.State != "idle") {
		return turn, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), s.limit)
	defer cancel()
	turn.Reply = s.finalMessage(ctx, server, ws, name)
	return turn, nil
}

func (s *Service) finalMessage(ctx context.Context, server, ws, name string) string {
	if server != "" || s.local.Home == "" || s.api.Configured() != nil {
		return ""
	}
	agents, err := s.api.ListAgents(ctx, ws)
	if err != nil {
		return ""
	}
	for _, agent := range agents {
		if agent.Name != name {
			continue
		}
		switch agent.Kind {
		case "opencode":
			port, err := s.readPort(ctx, path.Join(s.local.Home, root, ws, ".utena", "opencode", name, "port"))
			if err != nil || s.local.Feed == nil {
				return ""
			}
			text, _ := s.local.Feed.LastReply(ctx, port)
			return text
		case "claude":
			if agent.ConversationID == nil {
				return ""
			}
			dir := notAlnum.ReplaceAllString(path.Join(s.local.Home, root, ws), "-")
			text, err := s.files.ReadFile(ctx, path.Join(s.local.Home, ".claude", "projects", dir, *agent.ConversationID+".jsonl"))
			if err != nil {
				return ""
			}
			return lastClaudeReply(text)
		}
	}
	return ""
}

// lastClaudeReply is the text of the last assistant entry of a Claude conversation file (one JSON
// object per line) that has text in it, looking back only to the last prompt: a user entry that is
// not a tool result. A turn that ended without text has no reply.
func lastClaudeReply(transcript string) string {
	lines := strings.Split(transcript, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		var entry struct {
			Type    string `json:"type"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(lines[i]), &entry) != nil {
			continue
		}
		if entry.Type == "user" && !isToolResult(entry.Message.Content) {
			return ""
		}
		if entry.Type != "assistant" {
			continue
		}
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(entry.Message.Content, &blocks) != nil {
			continue
		}
		var texts []string
		for _, b := range blocks {
			if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				texts = append(texts, b.Text)
			}
		}
		if len(texts) > 0 {
			return strings.TrimSpace(strings.Join(texts, "\n\n"))
		}
	}
	return ""
}

// isToolResult reports whether a user entry's content is the result of a tool call, not a prompt.
func isToolResult(content json.RawMessage) bool {
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type == "tool_result" {
			return true
		}
	}
	return false
}
