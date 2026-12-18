package main

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
)

// watchExitGaveUp is the exit of a watch that was cancelled (Ctrl-C, SIGTERM): it did not match, so run it again.
const watchExitGaveUp = 5

type watchEvents struct {
	Items []api.WorkItem `json:"items"`
}

type watchFlags struct {
	filter workFilter
	once   bool
	asJSON bool
}

func (fl *watchFlags) addFlags(cmd *cobra.Command) {
	fl.filter.watch = true
	fl.filter.addFlags(cmd)
	cmd.Flags().BoolVar(&fl.filter.closed, "closed", false, "renamed --state closed")
	hideRenamedFlag(cmd, "closed")
	cmd.Flags().BoolVar(&fl.once, "once", false, "exit 0 after the first poll that has an event")
	cmd.Flags().BoolVar(&fl.asJSON, "json", false, "print one {\"items\":[...]} line per poll that has events")
}

func (fl *watchFlags) validate(cmd *cobra.Command, step string) error {
	return fl.filter.validate(cmd, step)
}

// watchQuietPolls is how many polls without an event or an error pass before the watch says on stderr that it is alive.
const watchQuietPolls = 6

type workWatch struct {
	watchFlags
	quiet    int
	started  bool
	seen     map[string]string
	order    []string
	noGoals  bool
	capNoted bool
}

func watchKey(it api.WorkItem) string {
	tags := slices.Clone(it.Tags)
	slices.Sort(tags)
	return strings.Join([]string{it.ID, it.Status, it.Assignee, strings.Join(tags, ",")}, "\x00")
}

// held is a watch of what one principal holds (--assignee P, and --mine alone, which is --assignee me):
// like --state ready, its first poll's matches are events, so a task already held wakes it at once.
func (f workFilter) held() bool { return f.assignee != "" && !f.done && !f.closed }

func (w *workWatch) events(ctx context.Context, client *api.Client, items []api.WorkItem) ([]api.WorkItem, error) {
	current := make(map[string]string, len(items))
	var order []string
	for _, it := range items {
		current[it.ID] = watchKey(it)
		if w.filter.closed {
			order = append(order, it.ID)
		}
	}
	var events []api.WorkItem
	switch {
	case w.filter.closed:
		if w.started {
			for _, id := range w.order {
				if _, ok := current[id]; ok {
					continue
				}
				shown, err := client.ShowWork(ctx, id)
				if err != nil {
					return nil, err
				}
				if shown.Item.Status == "closed" {
					events = append(events, shown.Item)
				}
			}
		}
	case w.started || w.filter.ready || w.filter.held():
		for _, it := range items {
			// A done watch is woken by an item that enters the list, not by one that stays and changes.
			if before, ok := w.seen[it.ID]; !ok || (before != current[it.ID] && !w.filter.done) {
				events = append(events, it)
			}
		}
	}
	w.started = true
	w.seen = current
	w.order = order
	return events, nil
}

// poll is one pass, all of it under one deadline so that nothing in it can wait for ever.
func (w *workWatch) poll(cmd *cobra.Command, id identity, timeout time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
	defer cancel()
	list, err := id.client.ListWork(ctx, w.filter.query())
	if err != nil {
		return false, err
	}
	if list.NoGoals && !w.noGoals {
		w.noGoals = true
		printf(cmd.ErrOrStderr(), "utena: work watch: no goals are given to workspace %s\n", id.ws)
	}
	if len(list.Items) >= api.WorkListLimit && !w.capNoted {
		w.capNoted = true
		printf(cmd.ErrOrStderr(), "utena: work watch: showing the first %d items\n", api.WorkListLimit)
	}
	events, err := w.events(ctx, id.client, list.Items)
	if err != nil {
		return false, err
	}
	if len(events) == 0 {
		w.quiet++
		if w.quiet%watchQuietPolls == 0 {
			printf(cmd.ErrOrStderr(), "utena: work watch: still watching, no change in %d polls\n", w.quiet)
		}
		return false, nil
	}
	w.quiet = 0
	if w.asJSON {
		printJSON(cmd.OutOrStdout(), watchEvents{Items: events})
	} else {
		for _, it := range events {
			printf(cmd.OutOrStdout(), "%s\n", strings.Join(workCells(it), "\t"))
		}
	}
	return w.once, nil
}

// transientPollError is a failure the next poll may not meet again: a deadline, the network, or a server error.
// Anything else (refused, not found, an expired login) needs a person and ends the watch.
func transientPollError(err error) bool {
	var apiErr *api.Error
	if errors.As(err, &apiErr) {
		return apiErr.Status >= 500
	}
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr)
}

func newWorkWatch(e workCtx) *cobra.Command {
	var c caller
	var fl watchFlags
	cmd := &cobra.Command{
		Use:   "watch [-p PROJECT] [--tag TAG]... [--state open|ready|blocked|closed|done] [--assignee P] [--approver P] [--creator P] [--once] [--json]",
		Short: "Poll the work and print the items that appear or change",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			const step = "watch"
			if err := fl.validate(cmd, step); err != nil {
				return err
			}
			id, err := e.identify(cmd, step, c)
			if err != nil {
				return err
			}
			w := &workWatch{watchFlags: fl}
			interval := e.lookup.env.watchIntervalValue()
			timeout := e.lookup.env.watchPollTimeoutValue()
			for {
				done, err := w.poll(cmd, id, timeout)
				if err != nil && cmd.Context().Err() != nil {
					return &exitCodeError{code: watchExitGaveUp}
				}
				if err != nil && !transientPollError(err) {
					return repoFail(cmd, "work watch", err)
				}
				if err != nil {
					// A poll that timed out, lost the network or met a server error says so and is tried again on the next interval.
					w.quiet = 0
					printf(cmd.ErrOrStderr(), "utena: work watch: poll failed, trying again in %s: %v\n", interval, err)
				}
				if done {
					return nil
				}
				timer := time.NewTimer(interval)
				select {
				case <-cmd.Context().Done():
					timer.Stop()
					printf(cmd.ErrOrStderr(), "utena: work watch: %v\n", cmd.Context().Err())
					return &exitCodeError{code: watchExitGaveUp}
				case <-timer.C:
				}
			}
		},
	}
	addCaller(cmd, &c)
	fl.addFlags(cmd)
	return cmd
}
