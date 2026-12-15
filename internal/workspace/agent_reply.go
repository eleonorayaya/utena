package workspace

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"strings"
	"time"
)

var notAlnum = regexp.MustCompile("[^A-Za-z0-9]")

// withReply adds the final message of the agent's turn to a turn that ended done or idle. A reply
// that can't be read leaves the turn as it is: the state and exit code of the turn do not depend on it.
func (s *Service) withReply(parent context.Context, server, ws, name string, turn Turn, err error) (Turn, error) {
	if err != nil || (turn.State != "done" && turn.State != "idle") {
		return turn, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), s.limit+replyWait)
	defer cancel()
	turn.Reply = s.finalMessage(ctx, server, ws, name)
	return turn, nil
}

// replyWait and replyPoll bound the retry of the transcript read: Claude Code can write the final
// entry a moment after the turn is seen to end.
const (
	replyWait = 5 * time.Second
	replyPoll = 200 * time.Millisecond
)

// awaitClaudeReply reads the transcript until it holds the turn's final message, for at most wait.
// No reply after that is no reply: the turn is not affected.
func (s *Service) awaitClaudeReply(ctx context.Context, file string, wait, poll time.Duration) string {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		if text, err := s.files.ReadFile(ctx, file); err == nil {
			if reply := lastClaudeReply(text); reply != "" {
				return reply
			}
		}
		if sleepFor(ctx, poll) != nil {
			return ""
		}
	}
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
			return s.awaitClaudeReply(ctx, path.Join(s.local.Home, ".claude", "projects", dir, *agent.ConversationID+".jsonl"), replyWait, replyPoll)
		}
	}
	return ""
}

// lastClaudeReply is the final message of the last turn of a Claude conversation file (one JSON
// object per line): the text of the assistant entries after the last user entry (a prompt or a tool
// result) and after the last entry that calls a tool. Claude Code writes one entry per content block,
// so the final message can span several entries. A turn whose last assistant entry calls a tool has
// not ended on text: a sentence before the call is mid-turn, so there is no reply.
func lastClaudeReply(transcript string) string {
	lines := strings.Split(transcript, "\n")
	var parts []string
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
		if entry.Type == "user" {
			break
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
		toolCall := false
		for _, b := range blocks {
			switch {
			case b.Type == "tool_use":
				toolCall = true
			case b.Type == "text" && strings.TrimSpace(b.Text) != "":
				texts = append(texts, b.Text)
			}
		}
		if toolCall && !endsOnText(blocks) {
			if len(parts) == 0 {
				return ""
			}
			break
		}
		if len(texts) > 0 {
			parts = append([]string{strings.Join(texts, "\n\n")}, parts...)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

// endsOnText reports whether the last content block is text.
func endsOnText(blocks []struct {
	Type string `json:"type"`
	Text string `json:"text"`
},
) bool {
	return len(blocks) > 0 && blocks[len(blocks)-1].Type == "text"
}
