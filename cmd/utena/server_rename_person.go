package main

import (
	"errors"
	"io"
	"log/slog"
	"regexp"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/work"
)

var loginUUID = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func newServerRenamePerson(stderr io.Writer, env environment) *cobra.Command {
	var flagSettings config.Server
	var flagWork config.Work
	var dry bool
	cmd := &cobra.Command{
		Use:   "rename-person UUID NAME [--dry-run]",
		Short: "Move what is stored under a login (its UUID) to a person by name",
		Long: "Move what is stored under person:UUID to person:NAME: open items' holder and approver label in the work store,\n" +
			"and the author of artifact versions. NAME must already be a person the server knows. The server's own\n" +
			"configuration says which database and work store to use. Running it again changes nothing more.\n" +
			"Exit 1 when NAME is not a known person or nothing is stored under UUID. --dry-run lists the items and writes nothing.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			fail := func(code int, format string, a ...any) error {
				printf(stderr, "utena: server rename-person: "+format+"\n", a...)
				return &exitCodeError{code: code}
			}
			uuid, name := args[0], args[1]
			if !loginUUID.MatchString(uuid) {
				return fail(exitcode.Usage, "%q is not a UUID", uuid)
			}
			if !api.PersonPattern().MatchString(name) {
				return fail(exitcode.Usage, "name %q must match %s", name, api.PersonPattern())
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
			svc := person.NewService(person.NewStore(db), func() time.Time { return time.Now().UTC() })
			res, err := svc.RenameLogin(ctx, uuid, name, work.NewClient(workAPI, workSettings.TimeoutValue()), dry)
			switch {
			case errors.Is(err, person.ErrUnknownName), errors.Is(err, person.ErrNowhere):
				return fail(exitcode.Failure, "%v", err)
			case err != nil:
				return fail(exitcode.Other, "%v", err)
			}
			verb := "renamed"
			if dry {
				verb = "would rename"
				for _, id := range res.Items {
					printf(cmd.OutOrStdout(), "%s\n", id)
				}
			}
			printf(cmd.OutOrStdout(), "%s %d items, %d artifacts\n", verb, len(res.Items), res.Artifacts)
			return nil
		},
	}
	flagSettings.RegisterFlags(cmd.Flags())
	flagWork.RegisterFlags(cmd.Flags())
	cmd.Flags().BoolVar(&dry, "dry-run", false, "say what would change and write nothing")
	return cmd
}
