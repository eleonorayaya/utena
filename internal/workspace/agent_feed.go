package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/opencode"
	"github.com/eleonorayaya/utena/internal/rex"
)

const feedGrace = time.Second

func (s *Service) rowKind(ctx context.Context, ws, name string) (string, error) {
	if err := s.api.Configured(); err != nil {
		var coded interface{ ExitCode() int }
		if errors.As(err, &coded) {
			return "", &Error{Code: coded.ExitCode(), Err: err}
		}
		return "", nil
	}
	agents, err := s.api.ListAgents(ctx, ws)
	if err != nil {
		if notFoundErr(err) {
			return "", nil
		}
		return "", serverError("server", err)
	}
	for _, agent := range agents {
		if agent.Name == name {
			return agent.Kind, nil
		}
	}
	return "", nil
}

type feedItem struct {
	update opencode.Update
	closed bool
	err    error
}

type feed struct {
	items   chan feedItem
	initial opencode.Update
	cancel  context.CancelFunc
	events  *opencode.Stream
	wg      sync.WaitGroup
}

func (fd *feed) stop() {
	fd.cancel()
	fd.events.Close()
	fd.wg.Wait()
}

func (fd *feed) send(ctx context.Context, item feedItem) {
	select {
	case fd.items <- item:
	case <-ctx.Done():
	}
}

type link struct {
	port   int
	events *opencode.Stream
	ctx    context.Context
	cancel context.CancelFunc
}

func (f *follower) connect(ws, name string) (*link, error) {
	s := f.svc
	if s.local.Home == "" {
		return nil, &Error{Code: ExitRex, Err: errors.New("feed: the home directory is unknown, so the port file can't be found")}
	}
	file := path.Join(s.local.Home, root, ws, ".utena", "opencode", name, "port")
	limit, cancelLimit := context.WithTimeout(f.ctx, s.limit)
	defer cancelLimit()
	feedCtx, cancel := context.WithCancel(f.parent)
	var delay time.Duration
	var last error
	for {
		port, err := s.readPort(limit, file)
		if err == nil {
			var events *opencode.Stream
			events, err = s.local.Feed.Events(feedCtx, port)
			if err == nil {
				return &link{port: port, events: events, ctx: feedCtx, cancel: cancel}, nil
			}
		}
		last = err
		delay = nextDelay(delay)
		if err := waitRetry(limit, f.pane.stream, f.pane.id, delay); err != nil {
			cancel()
			switch {
			case errors.Is(err, errPaneGone):
				return nil, &Error{Code: ExitNoHost, Err: fmt.Errorf("follow events: %w", err)}
			case f.deadlineHit():
				return nil, nil
			case limit.Err() != nil && f.ctx.Err() == nil:
				return nil, &Error{Code: ExitRex, Err: fmt.Errorf("feed: no answer from opencode for %s within %s: %v", name, s.limit, last)}
			}
			return nil, streamError(err)
		}
	}
}

func (s *Service) readPort(ctx context.Context, file string) (int, error) {
	text, err := s.files.ReadFile(ctx, file)
	if err != nil {
		return 0, err
	}
	port, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("port file: %q is not a port", strings.TrimSpace(text))
	}
	return port, nil
}

func (f *follower) startFeed(ws, name string) (*feed, error) {
	l, err := f.connect(ws, name)
	if err != nil || l == nil {
		return nil, err
	}
	events, feedCtx := l.events, l.ctx
	snapCtx, cancelSnap := context.WithTimeout(f.ctx, f.svc.limit)
	snap, err := f.svc.local.Feed.Snapshot(snapCtx, l.port)
	cancelSnap()
	if err != nil {
		l.cancel()
		events.Close()
		if f.deadlineHit() {
			return nil, nil
		}
		return nil, &Error{Code: ExitRex, Err: fmt.Errorf("status: %w", err)}
	}
	tracker := opencode.NewTracker(snap)
	fd := &feed{items: make(chan feedItem), initial: tracker.State(), cancel: l.cancel, events: events}
	fd.wg.Add(2)
	go func() {
		defer fd.wg.Done()
		for {
			ev, err := events.Next(feedCtx)
			if err != nil {
				if feedCtx.Err() == nil {
					if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
						err = errors.New("the opencode event stream ended")
					} else {
						err = fmt.Errorf("the opencode event stream failed: %w", err)
					}
					fd.send(feedCtx, feedItem{err: err})
				}
				return
			}
			if update, ok := tracker.Apply(ev); ok {
				fd.send(feedCtx, feedItem{update: update})
			}
		}
	}()
	go func() {
		defer fd.wg.Done()
		for {
			event, err := f.pane.stream.Next(feedCtx)
			if err != nil {
				if feedCtx.Err() == nil {
					fd.send(feedCtx, feedItem{err: streamError(err)})
				}
				return
			}
			if event.BlockID == f.pane.id && (event.Kind == rex.KindBlockClosed || event.Kind == rex.KindChildExited) {
				fd.send(feedCtx, feedItem{closed: true})
				return
			}
		}
	}()
	return fd, nil
}

func paneGone() error {
	return &Error{Code: ExitNoHost, Err: errors.New("follow events: the pane closed or its program exited")}
}

func (f *follower) followOpenCode(ws, name, prompt string) (Turn, error) {
	fd, err := f.startFeed(ws, name)
	if err != nil {
		return Turn{}, err
	}
	if fd == nil {
		return f.timeout("feed"), nil
	}
	defer fd.stop()
	initial := fd.initial
	if initial.State == "blocked" {
		if err := f.svc.client.Send(f.parent, f.pane.target, f.pane.id, prompt); err != nil {
			return Turn{}, classifyStep("send", err)
		}
		f.typed = "unconfirmed"
		f.dialog = true
		return f.feedFollow(fd, true)
	}
	if initial.State == "working" {
		if f.opts.NoWait {
			if err := f.submit(prompt); err != nil {
				return Turn{}, err
			}
			return Turn{State: "sent", Typed: f.typed}, nil
		}
		turn, err := f.feedFollow(fd, false)
		if err != nil || turn.State == "timeout" || turn.State == "stuck" || turn.State == "blocked" {
			return turn, err
		}
	}
	if f.deadlineHit() {
		return f.timeout(""), nil
	}
	if err := f.submit(prompt); err != nil {
		return Turn{}, err
	}
	return f.feedFollow(fd, true)
}

func feedTurn(u opencode.Update) Turn {
	return Turn{State: u.State, Kind: u.Kind, Msg: u.Msg}
}

func (f *follower) ended(u opencode.Update) Turn {
	turn := feedTurn(u)
	turn.Typed = f.typed
	return turn
}

func (f *follower) feedFollow(fd *feed, needWorking bool) (Turn, error) {
	started := !needWorking
	last := time.Now()
	var window time.Duration
	var confirmBy time.Time
	if needWorking {
		window = confirmWindow(f.opts.Stuck)
		confirmBy = last.Add(window)
	}
	for {
		if f.deadlineHit() {
			return f.timeout(""), nil
		}
		if !started && !time.Now().Before(confirmBy) {
			if f.opts.NoWait {
				return Turn{State: "sent", Typed: f.typed}, nil
			}
			return Turn{}, f.unconfirmed(window)
		}
		var stuck <-chan time.Time
		timer := (*time.Timer)(nil)
		switch {
		case !started:
			timer = time.NewTimer(time.Until(confirmBy))
			stuck = timer.C
		case f.opts.Stuck > 0:
			timer = time.NewTimer(time.Until(last.Add(f.opts.Stuck)))
			stuck = timer.C
		}
		var item feedItem
		select {
		case <-f.ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return f.fail("", classifyStep("follow events", f.ctx.Err()))
		case <-stuck:
			if f.deadlineHit() {
				return f.timeout(""), nil
			}
			if !started {
				if f.opts.NoWait {
					return Turn{State: "sent", Typed: f.typed}, nil
				}
				return Turn{}, f.unconfirmed(window)
			}
			return Turn{State: "stuck", Msg: "no progress on the agent for " + f.opts.Stuck.String(), Typed: f.typed}, nil
		case item = <-fd.items:
		}
		if timer != nil {
			timer.Stop()
		}
		if item.err != nil {
			item = f.afterFeedError(fd, item)
		}
		switch {
		case item.closed:
			return Turn{}, paneGone()
		case item.err != nil:
			return f.fail("", classifyStep("follow events", item.err))
		}
		u := item.update
		if u.Progress || u.State != "" {
			last = time.Now()
		}
		switch u.State {
		case "working":
			if !started {
				started = true
				f.typed = "yes"
				if f.opts.NoWait {
					return Turn{State: "sent", Typed: f.typed}, nil
				}
			}
		case "error":
			return f.ended(u), nil
		case "idle", "blocked":
			if !started && f.dialog {
				f.typed = "yes"
				if f.opts.NoWait {
					return Turn{State: "sent", Typed: f.typed}, nil
				}
				started = true
			}
			if started {
				return f.ended(u), nil
			}
		}
	}
}

func (f *follower) afterFeedError(fd *feed, item feedItem) feedItem {
	grace := time.NewTimer(feedGrace)
	defer grace.Stop()
	select {
	case next := <-fd.items:
		if next.closed {
			return next
		}
	case <-grace.C:
	case <-f.ctx.Done():
	}
	return item
}
