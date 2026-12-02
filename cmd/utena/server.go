package main

import (
	"io"
	"log/slog"
	"net"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/server"
)

func newServer(stderr io.Writer, env environment) *cobra.Command {
	var flagSettings config.Server
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Run the record service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fail := func(code int, format string, args ...any) error {
				printf(stderr, "utena: server: "+format+"\n", args...)
				return &exitCodeError{code: code}
			}

			path, err := config.Path(env.lookup, env.userConfigDir)
			if err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			var cfg config.Config
			cfg.Server.Defaults()
			if _, err := config.Load(path, &cfg); err != nil {
				return fail(exitcode.Failure, "%s: %v", path, err)
			}
			cfg.Server.ApplyEnv(env.lookup)
			cfg.Server.ApplyFlags(cmd.Flags())
			if err := cfg.Server.Validate(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			s := cfg.Server

			logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: s.LogLevelValue()}))
			queryLogger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: s.DatabaseLogLevelValue()}))

			ctx := cmd.Context()
			db, err := database.New(s.DatabaseURL, s.DatabaseTimeoutValue(), queryLogger)
			if err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			defer func() { _ = db.Close() }()
			if err := db.Ping(ctx); err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			if err := db.Migrate(ctx, logger); err != nil {
				return fail(exitcode.Failure, "%v", err)
			}

			ln, err := net.Listen("tcp", s.Listen)
			if err != nil {
				return fail(exitcode.Failure, "listen: %v", err)
			}
			hosts := host.NewService(host.NewStore(db))
			handler := server.NewRouter(logger,
				health.NewController(health.NewService(db), logger),
				host.NewController(hosts, logger),
				roster.NewController(roster.NewService(roster.NewStore(db), hosts), logger),
				repo.NewController(repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db)), logger),
			)
			if err := server.Run(ctx, ln, handler, s.ShutdownTimeoutValue(), logger); err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			return nil
		},
	}
	flagSettings.RegisterFlags(cmd.Flags())
	return cmd
}
