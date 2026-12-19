package main

import (
	"errors"
	"io"
	"log/slog"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/work"
)

func newServerHandOver(stderr io.Writer, env environment) *cobra.Command {
	var flagSettings config.Server
	var flagWork config.Work
	cmd := &cobra.Command{
		Use:   "hand-over PERSON",
		Short: "Give today's projects, repos, hosts, workspaces, agents and held work to PERSON, once",
		Long: "Give today's projects, repos, hosts, workspaces, agents and held work to PERSON (NAME or person:NAME).\n" +
			"The server's own configuration says which database and work store to use. Run it once, then restart the\n" +
			"server. Running it again for the same person adds what is new; naming another person exits 1.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fail := func(code int, format string, a ...any) error {
				printf(stderr, "utena: server hand-over: "+format+"\n", a...)
				return &exitCodeError{code: code}
			}
			person, err := grant.Person(args[0])
			if err != nil {
				return fail(exitcode.Usage, "%v", err)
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
			res, err := grant.NewStore(db).HandOver(ctx, person, work.NewClient(workAPI, workSettings.TimeoutValue()))
			var app *apperror.Error
			switch {
			case errors.As(err, &app) && app.Category == apperror.Conflict:
				return fail(exitcode.Failure, "%s", app.Message)
			case err != nil:
				return fail(exitcode.Other, "%v", err)
			}
			printf(cmd.OutOrStdout(), "handed over to %s: %d added, %d already present\n", res.Person, res.Added, res.Present)
			return nil
		},
	}
	flagSettings.RegisterFlags(cmd.Flags())
	flagWork.RegisterFlags(cmd.Flags())
	return cmd
}
