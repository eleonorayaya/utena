package workspace

import (
	"context"
	"fmt"

	"github.com/eleonorayaya/utena/internal/rex"
)

// The state of a turn is files under $HOME/utena/workspaces/WS/.utena/turn/NAME/ on the agent's
// host, written through Rex: parent (who gave the agent work last), lease.ID (a call that waits for
// the turn to end), turn (a counter), and done.N (the turn N has ended; made with mkdir, which is
// atomic, so only one of a waiting call and a watcher marks it).
const (
	// registerScript writes the parent ($3, when not empty) and takes or refreshes the lease ($4, when not empty).
	registerScript = `d="$HOME/utena/workspaces/$1/.utena/turn/$2" && mkdir -p "$d" || exit 1
if [ -n "$3" ]; then printf '%s\n' "$3" > "$d/parent.tmp" && mv "$d/parent.tmp" "$d/parent" || exit 1; fi
if [ -n "$4" ]; then : > "$d/lease.$4" || exit 1; fi`
	// endScript marks the turn done when $4 is "done", then removes the lease $3: in that order, so a
	// watcher that finds no lease finds the mark too.
	endScript = `d="$HOME/utena/workspaces/$1/.utena/turn/$2"
if [ "$4" = done ]; then n=$(cat "$d/turn" 2>/dev/null || echo 0); mkdir "$d/done.$n" 2>/dev/null; fi
rm -f "$d/lease.$3"`
)

// lease is a waiting call's claim on the end of the turn it follows.
type lease struct {
	target   rex.Target
	ws, name string
	id       string
	released bool
}

// register writes the parent (the caller, when known) and, for a call that waits, takes a lease. It
// runs before the text is typed, so a turn that ends at once still finds the lease. A call that
// neither waits nor knows its caller has nothing to write.
func (s *Service) register(ctx context.Context, target rex.Target, ws, name string, wait bool) (*lease, error) {
	var l *lease
	id := ""
	if wait {
		l = &lease{target: target, ws: ws, name: name, id: s.suffix()}
		id = l.id
	}
	if s.Caller == "" && !wait {
		return nil, nil
	}
	if err := s.client.RunScript(ctx, target, registerScript, []string{ws, name, s.Caller, id}); err != nil {
		return nil, classifyStep("turn", fmt.Errorf("record the caller of %s: %w", name, err))
	}
	return l, nil
}

// refresh keeps the lease young while the call polls. A failed refresh is ignored: the lease then
// ages out, and the worst case is a second report of the same turn.
func (l *lease) refresh(ctx context.Context, s *Service) {
	if l == nil || l.released {
		return
	}
	_ = s.client.RunScript(ctx, l.target, registerScript, []string{l.ws, l.name, "", l.id})
}

// release ends the call's wait: when the turn ended (done, idle or error), it marks the turn done,
// then it removes the lease. Only the first release does anything.
func (s *Service) release(ctx context.Context, l *lease, turn Turn, err error) {
	if l == nil || l.released {
		return
	}
	l.released = true
	mark := ""
	if err == nil {
		switch turn.State {
		case "done", "idle", "error":
			mark = "done"
		}
	}
	// A failed release leaves a lease that ages out; the call's own result is not changed by it.
	_ = s.client.RunScript(context.WithoutCancel(ctx), l.target, endScript, []string{l.ws, l.name, l.id, mark})
}
