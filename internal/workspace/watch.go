package workspace

import (
	"context"
	"fmt"
	"io"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

// WatchLabel is the label of the pane that runs the turn watcher; its own status is not a turn.
const WatchLabel = "turn-watch"

const (
	// exitTurnSkip is the exit status of the claim script when there is nothing to deliver.
	exitTurnSkip = 10

	// countScript starts turn N+1: the counter is the file turn of the agent ($2).
	countScript = `d="$HOME/utena/workspaces/$1/.utena/turn/$2" && mkdir -p "$d" || exit 1
n=$(cat "$d/turn" 2>/dev/null || echo 0)
printf '%s\n' $((n + 1)) > "$d/turn.tmp" && mv "$d/turn.tmp" "$d/turn"`
	// claimScript is the watcher's claim on the end of the turn: it exits 10 when a call marked the
	// turn first (mkdir fails) or a waiting call's lease is younger than $3 minutes. It moves the
	// from file of the turn to from.taken, so the next turn starts without one.
	claimScript = `d="$HOME/utena/workspaces/$1/.utena/turn/$2"
[ -d "$d" ] || exit 10
n=$(cat "$d/turn" 2>/dev/null || echo 0)
mkdir "$d/done.$n" 2>/dev/null || exit 10
rm -f "$d/from.taken"
[ -f "$d/from" ] && mv "$d/from" "$d/from.taken"
[ -z "$(find "$d" -name 'lease.*' -mmin -"$3" 2>/dev/null)" ] || exit 10`
	// fromScript records, before a report is typed, whose report begins the agent's next turn ($3).
	fromScript = `d="$HOME/utena/workspaces/$1/.utena/turn/$2" && mkdir -p "$d" || exit 1
printf '%s\n' "$3" > "$d/from.tmp" && mv "$d/from.tmp" "$d/from"`
)

// WatchLoop is the script of the turn-watch pane: it runs the watcher again after it exits, like the park loop, so a crash or a Rex
// reconnect does not leave the workspace without one; the workspace's session ending closes it.
const WatchLoop = `while :; do utena agent watch "$1"; sleep 5; done`

// startWatcher opens the turn-watch pane of workspace ws.
func (s *Service) startWatcher(ctx context.Context, target rex.Target, ws string) error {
	if _, err := s.client.RunPane(ctx, target, WatchLabel, WatchLoop, []string{ws}); err != nil {
		return classifyStep("start", err)
	}
	return nil
}

// WatchOptions is what WatchTurns needs besides the workspace.
type WatchOptions struct {
	// ServerOf is the Rex server of a workspace, which a parent may be in other than the watched one.
	// Nil means the server of the watched workspace.
	ServerOf func(ctx context.Context, ws string) (string, error)
	// Stderr gets one line for each report that is dropped.
	Stderr io.Writer
}

type watcher struct {
	svc    *Service
	ws     string
	target rex.Target
	server string
	opts   WatchOptions
	labels map[string]string // block id to agent label
	state  map[string]string // block id to its last root state
	errMu  sync.Mutex
	// parents holds one lock per parent, so two reports to it are typed one after the other.
	parentsMu sync.Mutex
	parents   map[string]*sync.Mutex
	wg        sync.WaitGroup
}

// WatchTurns follows the agents of workspace ws through one Rex subscription and, when a turn ends
// that no call waited for, sends its final message to the agent's parent as a report. It returns
// when ctx ends or the event stream does.
func (s *Service) WatchTurns(ctx context.Context, server, ws string, opts WatchOptions) error {
	if !namePattern.MatchString(ws) {
		return usageError("WS %q must match %s", ws, namePattern)
	}
	if err := s.requireServer(); err != nil {
		return err
	}
	if _, err := s.api.ListAgents(ctx, ws); err != nil {
		return serverError("server", err)
	}
	session, err := s.workspaceSession(ctx, server, ws)
	if err != nil {
		return err
	}
	w := &watcher{
		svc: s, ws: ws, server: server, opts: opts, target: rex.Target{Session: session.SessionID, Server: server},
		labels: map[string]string{}, state: map[string]string{}, parents: map[string]*sync.Mutex{},
	}
	stream, err := s.client.Subscribe(ctx, w.target)
	if err != nil {
		return classifyStep("watch", err)
	}
	defer stream.Close()
	if err := waitLive(ctx, stream); err != nil {
		return err
	}
	stream.Discard()
	defer w.wg.Wait()
	for {
		event, err := stream.Next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return streamError(err)
		}
		w.handle(ctx, event)
	}
}

func (w *watcher) handle(ctx context.Context, event rex.Event) {
	switch event.Kind {
	case rex.KindBlockClosed, rex.KindChildExited:
		delete(w.labels, event.BlockID)
		delete(w.state, event.BlockID)
	case rex.KindStatusChanged:
		if !rex.IsRoot(event.StatusID) {
			return
		}
		name := w.label(ctx, event.BlockID)
		before := w.state[event.BlockID]
		w.state[event.BlockID] = event.State
		if name == WatchLabel || !namePattern.MatchString(name) {
			return
		}
		switch event.State {
		case "working":
			if before != "working" && before != "blocked" {
				_ = w.run(ctx, countScript, name)
			}
		case "done", "idle":
			if before == "working" || before == "blocked" {
				w.end(ctx, name)
			}
		}
	}
}

// label is the agent label of a block, read again from Rex when the block is new.
func (w *watcher) label(ctx context.Context, id string) string {
	if name, ok := w.labels[id]; ok {
		return name
	}
	blocks, err := w.svc.client.ListBlocks(ctx, w.target)
	if err != nil {
		w.dropf("list panes: %v", err)
		return ""
	}
	for _, block := range blocks {
		if block.Label != "" {
			w.labels[block.BlockID] = block.Label
		}
	}
	return w.labels[id]
}

func (w *watcher) run(ctx context.Context, script, name string, extra ...string) error {
	err := w.svc.client.RunScript(ctx, w.target, script, append([]string{w.ws, name}, extra...))
	if err != nil && !exitStatus(err, exitTurnSkip) && ctx.Err() == nil {
		w.dropf("%s.%s: turn state: %v", w.ws, name, err)
	}
	return err
}

// end claims the end of a turn and, when it is the watcher's to report, delivers it. The claim is
// made here, in event order; only the delivery, which may wait for a blocked parent, runs apart.
func (w *watcher) end(ctx context.Context, name string) {
	window := max(int(math.Ceil(w.svc.stuckAfter().Minutes())), 1)
	if err := w.run(ctx, claimScript, name, strconv.Itoa(window)); err != nil {
		return
	}
	parent, from, err := w.readTurn(ctx, name)
	if err != nil {
		w.dropf("%s.%s: report dropped: %v", w.ws, name, err)
		return
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.deliver(ctx, name, parent, from)
	}()
}

// readTurn reads the parent and the from of the claimed turn from the agent's host.
func (w *watcher) readTurn(ctx context.Context, name string) (parent, from string, err error) {
	s := w.svc
	stage, err := s.files.MkdirTemp(ctx, "utena-turn-")
	if err != nil {
		return "", "", fmt.Errorf("stage: %w", err)
	}
	defer func() { _ = s.files.RemoveAll(context.WithoutCancel(ctx), stage) }()
	if err := s.client.Copy(ctx, w.server, []string{":" + root + "/" + w.ws + "/.utena/turn/" + name}, stage+"/"); err != nil {
		return "", "", fmt.Errorf("copy the turn files: %w", err)
	}
	dir := path.Join(stage, name)
	names, err := s.files.ReadDir(ctx, dir)
	if err != nil {
		return "", "", fmt.Errorf("read the turn files: %w", err)
	}
	read := func(file string) (string, error) {
		if !slices.Contains(names, file) {
			return "", nil
		}
		text, err := s.files.ReadFile(ctx, path.Join(dir, file))
		return strings.TrimSpace(text), err
	}
	if parent, err = read("parent"); err != nil {
		return "", "", err
	}
	from, err = read("from.taken")
	return parent, from, err
}

// deliver sends the final message of agent name to its parent, or drops it for one of the reasons
// of the design: no parent, a person, a loop, an empty message, a parent that is gone, or one that
// stays blocked on a dialog for the stuck window.
func (w *watcher) deliver(ctx context.Context, name, parent, from string) {
	self := w.ws + "." + name
	pws, pname, ok := strings.Cut(parent, ".")
	switch {
	case parent == "" || strings.HasPrefix(parent, "person:"):
		return
	case !ok || !namePattern.MatchString(pws) || !namePattern.MatchString(pname):
		w.dropf("%s: report dropped: parent %q is not WS.NAME", self, parent)
		return
	case parent == from:
		return
	}
	lock := w.parentLock(parent)
	lock.Lock()
	defer lock.Unlock()
	reply := strings.TrimSpace(w.svc.finalMessage(ctx, w.server, w.ws, name))
	if reply == "" {
		return
	}
	server := w.server
	if w.opts.ServerOf != nil {
		var err error
		if server, err = w.opts.ServerOf(ctx, pws); err != nil {
			w.dropf("%s: report dropped: the host of %s: %v", self, pws, err)
			return
		}
	}
	if !w.parentReady(ctx, server, pws, pname, self) {
		return
	}
	text := "[report from " + self + "]\n" + reply
	_, err := w.svc.SendAgent(ctx, server, pws, pname, text, FollowOptions{NoWait: true, Report: self})
	if err != nil && ctx.Err() == nil {
		w.dropf("%s: report dropped: send to %s: %v", self, parent, err)
	}
}

func (w *watcher) parentLock(parent string) *sync.Mutex {
	w.parentsMu.Lock()
	defer w.parentsMu.Unlock()
	if w.parents[parent] == nil {
		w.parents[parent] = &sync.Mutex{}
	}
	return w.parents[parent]
}

// parentReady waits while the parent is blocked on a dialog, for as long as the stuck window, and
// reports whether the report can be typed. A parent that has no pane or no status is gone.
func (w *watcher) parentReady(ctx context.Context, server, pws, pname, self string) bool {
	stuck := w.svc.stuckAfter()
	deadline := time.Now().Add(stuck)
	parent := pws + "." + pname
	for {
		target, block, err := w.svc.agentPane(ctx, server, pws, pname)
		if err != nil {
			w.dropf("%s: report dropped: %s is gone: %v", self, parent, err)
			return false
		}
		records, err := w.svc.client.ProgramStatus(ctx, target, block.BlockID)
		if err != nil {
			w.dropf("%s: report dropped: read the status of %s: %v", self, parent, err)
			return false
		}
		root, found := rex.Root(records)
		switch {
		case !found:
			w.dropf("%s: report dropped: %s reports no status", self, parent)
			return false
		case root.State != "blocked":
			return true
		case !time.Now().Before(deadline):
			w.dropf("%s: report dropped: %s stayed blocked on a dialog for %s", self, parent, stuck)
			return false
		}
		timer := time.NewTimer(pollInterval(stuck))
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
}

func (w *watcher) dropf(format string, args ...any) {
	if w.opts.Stderr == nil {
		return
	}
	w.errMu.Lock()
	defer w.errMu.Unlock()
	_, _ = fmt.Fprintf(w.opts.Stderr, "utena: agent watch: "+format+"\n", args...)
}

// recordFrom writes, before a report is typed, whose report begins the target's next turn.
func (s *Service) recordFrom(ctx context.Context, target rex.Target, ws, name, from string) error {
	if err := s.client.RunScript(ctx, target, fromScript, []string{ws, name, from}); err != nil {
		return classifyStep("turn", fmt.Errorf("record the report for %s: %w", name, err))
	}
	return nil
}
