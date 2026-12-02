package opencode

import (
	"encoding/json"
	"strings"
)

type Update struct {
	State    string
	Kind     string
	Msg      string
	Progress bool
}

type ask struct {
	id   string
	kind string
	msg  string
}

type Tracker struct {
	children map[string]bool
	busy     bool
	asks     []ask
	last     Update
}

func NewTracker(s Snapshot) *Tracker {
	t := &Tracker{children: map[string]bool{}}
	for _, session := range s.Sessions {
		if session.ParentID != "" {
			t.children[session.ID] = true
		}
	}
	for id, status := range s.Status {
		if !t.children[id] && status.Type != "idle" && status.Type != "" {
			t.busy = true
		}
	}
	for _, a := range s.Permissions {
		if !t.children[a.SessionID] {
			t.add(permissionAsk(a))
		}
	}
	for _, a := range s.Questions {
		if !t.children[a.SessionID] {
			t.add(questionAsk(a))
		}
	}
	t.last = t.derive()
	return t
}

func (t *Tracker) State() Update { return t.last }

func (t *Tracker) derive() Update {
	if len(t.asks) > 0 {
		return Update{State: "blocked", Kind: t.asks[0].kind, Msg: t.asks[0].msg}
	}
	if t.busy {
		return Update{State: "working"}
	}
	return Update{State: "idle"}
}

func (t *Tracker) add(a ask) {
	for _, have := range t.asks {
		if have.id == a.id {
			return
		}
	}
	t.asks = append(t.asks, a)
}

func (t *Tracker) remove(id string) {
	for i, have := range t.asks {
		if have.id == id {
			t.asks = append(t.asks[:i], t.asks[i+1:]...)
			return
		}
	}
}

func permissionAsk(a Ask) ask {
	return ask{id: a.ID, kind: "permission", msg: strings.Join(append([]string{a.Permission}, a.Patterns...), " ")}
}

func questionAsk(a Ask) ask {
	msg := ""
	if len(a.Questions) > 0 {
		msg = a.Questions[0].Header
	}
	return ask{id: a.ID, kind: "question", msg: msg}
}

type properties struct {
	Ask
	RequestID string `json:"requestID"`
	Status    struct {
		Type string `json:"type"`
	} `json:"status"`
	Info struct {
		ID        string `json:"id"`
		SessionID string `json:"sessionID"`
		ParentID  string `json:"parentID"`
	} `json:"info"`
	Part struct {
		SessionID string `json:"sessionID"`
	} `json:"part"`
	Error struct {
		Name string `json:"name"`
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
}

func (p properties) session(eventType string) string {
	switch {
	case p.SessionID != "":
		return p.SessionID
	case p.Info.SessionID != "":
		return p.Info.SessionID
	case p.Part.SessionID != "":
		return p.Part.SessionID
	case strings.HasPrefix(eventType, "session."):
		return p.Info.ID
	}
	return ""
}

func (t *Tracker) Apply(ev Event) (Update, bool) {
	if ev.Type == "server.heartbeat" || ev.Type == "server.connected" {
		return Update{}, false
	}
	var p properties
	if len(ev.Properties) > 0 {
		if err := json.Unmarshal(ev.Properties, &p); err != nil {
			return Update{}, false
		}
	}
	if p.Info.ParentID != "" && p.Info.ID != "" {
		t.children[p.Info.ID] = true
	}
	if sid := p.session(ev.Type); sid != "" && t.children[sid] {
		return Update{}, false
	}
	progress := strings.HasPrefix(ev.Type, "message.") || strings.HasPrefix(ev.Type, "session.")
	switch ev.Type {
	case "session.status":
		t.busy = p.Status.Type != "idle"
	case "session.idle":
		t.busy = false
	case "permission.asked":
		t.add(permissionAsk(p.Ask))
	case "permission.replied", "question.replied", "question.rejected":
		t.remove(p.RequestID)
	case "question.asked":
		t.add(questionAsk(p.Ask))
	case "session.error":
		msg := p.Error.Name
		if p.Error.Data.Message != "" {
			msg += ": " + p.Error.Data.Message
		}
		return Update{State: "error", Msg: msg, Progress: true}, true
	}
	next := t.derive()
	changed := next != t.last
	t.last = next
	if !changed {
		next = Update{}
	}
	next.Progress = progress || changed
	return next, next.State != "" || next.Progress
}
