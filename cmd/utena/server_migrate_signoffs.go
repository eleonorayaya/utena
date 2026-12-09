package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/work"
)

const (
	signOffLabel = "sign-off"
	gateKind     = "gate"
)

// signOffWork is what the migration needs of the work store.
type signOffWork interface {
	OpenSet(ctx context.Context, who string) ([]work.Item, error)
	AddNote(ctx context.Context, who string, it work.Item, note string) error
	Relabel(ctx context.Context, who, id string, add, remove []string) error
	Close(ctx context.Context, who, id, reason string, force bool) error
}

// openSignOffs are the open gates that carry the sign-off label.
func openSignOffs(set []work.Item) []work.Item {
	gates := slices.DeleteFunc(slices.Clone(set), func(it work.Item) bool {
		return it.Type != gateKind || it.Status == "closed" || !slices.Contains(it.Labels, signOffLabel)
	})
	slices.SortFunc(gates, func(a, b work.Item) int { return cmp.Compare(a.ID, b.ID) })
	return gates
}

// blocksGoal is the id of a goal the gate blocks, or "".
func blocksGoal(set []work.Item, gate string) string {
	for _, it := range set {
		if it.Type == "epic" && slices.Contains(it.After(), gate) {
			return it.ID
		}
	}
	return ""
}

type signOffReport struct {
	Migrated int
	Changed  int
	Skipped  int
	Failed   int
}

func signOffNote(gate work.Item) string {
	note := "Sign-off asked: " + gate.Title
	if gate.AwaitID != "" {
		note += "\nLink: " + gate.AwaitID
	}
	return note
}

// migrateSignOffs turns every open sign-off gate into an approval by person of the task it blocks, and
// closes the gate last, so a run that stops half way can be run again.
func migrateSignOffs(ctx context.Context, w signOffWork, person string, out io.Writer) (signOffReport, error) {
	var rep signOffReport
	set, err := w.OpenSet(ctx, person)
	if err != nil {
		return rep, err
	}
	tasks := map[string]work.Item{}
	for _, it := range set {
		if it.Type != gateKind && it.Type != "epic" {
			tasks[it.ID] = it
		}
	}
	for _, gate := range openSignOffs(set) {
		var blocked []work.Item
		for _, it := range tasks {
			if slices.Contains(it.After(), gate.ID) {
				blocked = append(blocked, it)
			}
		}
		slices.SortFunc(blocked, func(a, b work.Item) int { return cmp.Compare(a.ID, b.ID) })
		if len(blocked) == 0 {
			if goal := blocksGoal(set, gate.ID); goal != "" {
				rep.Failed++
				printf(out, "%s: skipped, it blocks the goal %s, which cannot be approved\n", gate.ID, goal)
				continue
			}
			if err := w.Close(ctx, person, gate.ID, "migrated: no open task waited on it", false); err != nil {
				rep.Failed++
				printf(out, "%s: failed: %v\n", gate.ID, err)
				continue
			}
			rep.Skipped++
			printf(out, "%s: closed, no open task waited on it\n", gate.ID)
			continue
		}
		failed := false
		for _, t := range blocked {
			t = tasks[t.ID]
			updated, changedFrom, err := migrateOne(ctx, w, person, gate, t)
			if err != nil {
				failed = true
				printf(out, "%s: failed on %s: %v\n", gate.ID, t.ID, err)
				continue
			}
			tasks[t.ID] = updated
			if changedFrom != "" {
				rep.Changed++
				printf(out, "changed approver %s to %s on %s\n", changedFrom, person, t.ID)
			}
		}
		if failed {
			rep.Failed++
			continue
		}
		if err := w.Close(ctx, person, gate.ID, "migrated to an approval of "+blocked[0].ID, false); err != nil {
			rep.Failed++
			printf(out, "%s: failed to close: %v\n", gate.ID, err)
			continue
		}
		rep.Migrated++
		printf(out, "%s: migrated to an approval of %s\n", gate.ID, blocked[0].ID)
	}
	return rep, nil
}

// migrateOne notes the question on the task, makes person its approver and marks it done. It returns the
// task as it now is and, when it replaced the approver of another, who that was.
func migrateOne(ctx context.Context, w signOffWork, person string, gate, t work.Item) (work.Item, string, error) {
	note := signOffNote(gate)
	if err := w.AddNote(ctx, person, t, note); err != nil {
		return t, "", err
	}
	if !strings.Contains(t.Notes, note) {
		t.Notes += "\n" + note
	}
	want := api.ApproverLabelPrefix + person
	var add, remove []string
	changedFrom := ""
	if have, ok := t.ApproverLabel(); !ok {
		add = append(add, want)
	} else if have != person {
		remove = append(remove, api.ApproverLabelPrefix+have)
		add = append(add, want)
		changedFrom = have
	}
	if !t.Marked() {
		add = append(add, api.DoneLabel)
	}
	if len(add) > 0 || len(remove) > 0 {
		if err := w.Relabel(ctx, person, t.ID, add, remove); err != nil {
			return t, "", err
		}
		t.Labels = append(slices.DeleteFunc(slices.Clone(t.Labels), func(l string) bool { return slices.Contains(remove, l) }), add...)
	}
	return t, changedFrom, nil
}

func newServerMigrateSignOffs(stderr io.Writer, env environment) *cobra.Command {
	var flagSettings config.Server
	var flagWork config.Work
	cmd := &cobra.Command{
		Use:   "migrate-signoffs",
		Short: "Turn the open sign-off gates into approvals by the person the hand-over named, once",
		Long: "Turn every open sign-off gate into an approval: the question becomes a note on the task the gate blocks,\n" +
			"the handed-over person becomes its approver, the task is marked done, and the gate is closed.\n" +
			"The server's own configuration says which database and work store to use. Run it right after installing\n" +
			"this build; running it again finds nothing left to do.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fail := func(code int, format string, a ...any) error {
				printf(stderr, "utena: server migrate-signoffs: "+format+"\n", a...)
				return &exitCodeError{code: code}
			}
			loaded, err := readConfig(env)
			if err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			cfg := loaded.cfg
			cfg.Server.ApplyEnv(env.lookup)
			cfg.Server.ApplyFlags(cmd.Flags())
			if err := cfg.Server.Validate(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			workSettings, err := workFrom(env, cmd.Flags(), cfg.Work)
			if err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			if err := workSettings.MissingServe(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			workAPI, err := bd.NewAPI(workSettings, nil)
			if err != nil {
				return fail(exitcode.Usage, "work: %v", err)
			}
			logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: cfg.Server.LogLevelValue()}))
			db, err := openDatabase(cfg.Server, slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: cfg.Server.DatabaseLogLevelValue()})))
			if err != nil {
				return fail(exitcode.Other, "%v", err)
			}
			defer func() { _ = db.Close() }()
			ctx := cmd.Context()
			if err := db.Ping(ctx); err != nil {
				return fail(exitcode.Other, "%v", err)
			}
			if err := db.Migrate(ctx, logger); err != nil {
				return fail(exitcode.Other, "%v", err)
			}
			person, err := grant.NewStore(db).HandedOver(ctx)
			if err != nil {
				return fail(exitcode.Other, "%v", err)
			}
			if person == "" {
				return fail(exitcode.Failure, "run server hand-over first")
			}
			out := cmd.OutOrStdout()
			rep, err := migrateSignOffs(ctx, work.NewClient(workAPI, workSettings.TimeoutValue()), person, out)
			if err != nil {
				return fail(exitcode.Other, "%v", err)
			}
			printf(out, "migrated %d, changed approver %d, skipped %d\n", rep.Migrated, rep.Changed, rep.Skipped)
			if rep.Failed > 0 {
				return fail(exitcode.Failure, "%d sign-off gates could not be migrated; run it again", rep.Failed)
			}
			return nil
		},
	}
	flagSettings.RegisterFlags(cmd.Flags())
	flagWork.RegisterFlags(cmd.Flags())
	return cmd
}

// warnOpenSignOffs logs how many open sign-off gates remain, from one read of the work store.
func warnOpenSignOffs(ctx context.Context, logger *slog.Logger, w signOffWork) {
	set, err := w.OpenSet(ctx, "owner")
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			logger.Debug("could not count the open sign-off gates", "error", err)
		}
		return
	}
	if n := len(openSignOffs(set)); n > 0 {
		logger.Warn(fmt.Sprintf("%d open sign-off gates remain: run utena server migrate-signoffs", n))
	}
}
