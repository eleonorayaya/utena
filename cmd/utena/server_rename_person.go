package main

import (
	"errors"
	"io"
	"log/slog"
	"regexp"
	"time"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/person"
)

var loginUUID = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func newServerRenamePerson(stderr io.Writer, env environment) *cobra.Command {
	var flagSettings config.Server
	var dry bool
	cmd := &cobra.Command{
		Use:   "rename-person UUID NAME [--dry-run]",
		Short: "Say which name a login (its UUID) goes by, so work held by it shows that name",
		Long: "Say which name a login goes by: UUID is the login's subject as the provider gives it, NAME the person's name.\n" +
			"The server's own configuration says which database to use. Running it again with the same pair changes\n" +
			"nothing; a name that another login holds exits 1. --dry-run says what would change and writes nothing.",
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
			svc := person.NewService(person.NewStore(db), func() time.Time { return time.Now().UTC() })
			result, err := svc.Rename(ctx, uuid, name, dry)
			if errors.Is(err, person.ErrNameTaken) {
				return fail(exitcode.Failure, "%s is held by another login", name)
			}
			if err != nil {
				return fail(exitcode.Other, "%v", err)
			}
			prefix := ""
			if dry {
				prefix = "would be: "
			}
			switch result {
			case "same":
				printf(cmd.OutOrStdout(), "%s is already %s\n", uuid, name)
			default:
				printf(cmd.OutOrStdout(), "%s%s %s as %s\n", prefix, uuid, map[string]string{"added": "named", "renamed": "renamed"}[result], name)
			}
			return nil
		},
	}
	flagSettings.RegisterFlags(cmd.Flags())
	cmd.Flags().BoolVar(&dry, "dry-run", false, "say what would change and write nothing")
	return cmd
}
