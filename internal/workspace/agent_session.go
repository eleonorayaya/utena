package workspace

import (
	"context"
	"time"
)

// SessionReader is a kind whose session id is made by the program, so the utena server learns it from the pane.
type SessionReader interface {
	Session(ctx context.Context) (string, error)
}

const (
	// sessionWait is how long a launch with a prompt waits for the program to make its session: the prompt
	// makes it. Without a prompt, or at a resume, the program has its session already or makes it when
	// someone types, so there is one look and no wait.
	sessionWait  = 10 * time.Second
	sessionRetry = 200 * time.Millisecond
)

// recordSession tells the utena server the session id of the agent that kind started, for a kind that has one
// of its own. It is best effort: an agent whose session is not recorded has no identity token (a WARN on the
// server in log mode), and it must not stop the agent that is already running.
func (s *Service) recordSession(ctx context.Context, kind Kind, ws, name string, wait time.Duration) {
	reader, ok := kind.(SessionReader)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, max(wait, time.Second))
	defer cancel()
	deadline := time.Now().Add(wait)
	for {
		if id, err := reader.Session(ctx); err == nil && id != "" {
			_ = s.api.RecordAgentSession(ctx, ws, name, id)
			return
		}
		if !time.Now().Add(sessionRetry).Before(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(sessionRetry):
		}
	}
}
