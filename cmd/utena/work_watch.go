package main

import (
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

type workWatch struct {
	watchFlags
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

func (w *workWatch) events(cmd *cobra.Command, client *api.Client, items []api.WorkItem) ([]api.WorkItem, error) {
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
				shown, err := client.ShowWork(cmd.Context(), id)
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
			if before, ok := w.seen[it.ID]; !ok || before != current[it.ID] {
				events = append(events, it)
			}
		}
	}
	w.started = true
	w.seen = current
	w.order = order
	return events, nil
}

func (w *workWatch) poll(cmd *cobra.Command, id identity) (bool, error) {
	list, err := id.client.ListWork(cmd.Context(), w.filter.query())
	if err != nil {
		return false, repoFail(cmd, "work watch", err)
	}
	if list.NoGoals && !w.noGoals {
		w.noGoals = true
		printf(cmd.ErrOrStderr(), "utena: work watch: no goals are given to workspace %s\n", id.ws)
	}
	if len(list.Items) >= api.WorkListLimit && !w.capNoted {
		w.capNoted = true
		printf(cmd.ErrOrStderr(), "utena: work watch: showing the first %d items\n", api.WorkListLimit)
	}
	events, err := w.events(cmd, id.client, list.Items)
	if err != nil {
		return false, repoFail(cmd, "work watch", err)
	}
	if len(events) == 0 {
		return false, nil
	}
	if w.asJSON {
		printJSON(cmd.OutOrStdout(), watchEvents{Items: events})
	} else {
		for _, it := range events {
			printf(cmd.OutOrStdout(), "%s\n", strings.Join(workCells(it), "\t"))
		}
	}
	return w.once, nil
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
			for {
				done, err := w.poll(cmd, id)
				if err != nil && cmd.Context().Err() != nil {
					return &exitCodeError{code: watchExitGaveUp}
				}
				if err != nil || done {
					return err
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
