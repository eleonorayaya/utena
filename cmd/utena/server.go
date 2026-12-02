package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/server"
)

func serverToken(env environment, path string, pathErr error) (string, error) {
	where := "environment " + config.EnvToken
	if pathErr == nil {
		where += " or the file " + config.TokenPath(path)
	}
	if pathErr != nil {
		path = ""
	}
	token, err := config.LoadToken(env.lookup, path)
	switch {
	case errors.Is(err, config.ErrNoToken):
		return "", fmt.Errorf("a token is required: set it in %s", where)
	case err != nil:
		return "", fmt.Errorf("%v (%s)", err, where)
	case len(token) < config.MinTokenLength:
		return "", fmt.Errorf("the token must be at least %d characters (%s)", config.MinTokenLength, where)
	}
	return token, nil
}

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

			path, pathErr := config.Path(env.lookup, env.userConfigDir)
			_, hasEnvToken := env.lookup(config.EnvToken)
			if pathErr != nil && !hasEnvToken {
				return fail(exitcode.Failure, "%v", pathErr)
			}
			var cfg config.Config
			cfg.Server.Defaults()
			if pathErr == nil {
				if _, err := config.Load(path, &cfg); err != nil {
					return fail(exitcode.Failure, "%s: %v", path, err)
				}
			}
			cfg.Server.ApplyEnv(env.lookup)
			cfg.Server.ApplyFlags(cmd.Flags())
			if err := cfg.Server.Validate(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			token, err := serverToken(env, path, pathErr)
			if err != nil {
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
			repos := repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db))
			rosters := roster.NewService(roster.NewStore(db), hosts)
			projects := project.NewService(project.NewStore(db), hosts, repos)
			handler := server.NewHandler(logger, token,
				health.NewController(health.NewService(db), logger),
				host.NewController(hosts, logger),
				roster.NewController(rosters, logger),
				repo.NewController(repos, logger),
				project.NewController(projects, logger),
				assignment.NewController(assignment.NewService(assignment.NewStore(db), hosts, rosters, projects), logger),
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
