package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/oidc"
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

func noToken(env environment, path string, pathErr error) error {
	if pathErr != nil {
		path = ""
	}
	_, err := config.LoadToken(env.lookup, path)
	if errors.Is(err, config.ErrNoToken) {
		return nil
	}
	where := "environment " + config.EnvToken
	if pathErr == nil {
		where += " and remove the file " + config.TokenPath(path)
	}
	return fmt.Errorf("server.auth is oidc, so a token must not be set: unset %s", where)
}

// openDatabase is the one place that picks the database from server.database_url.
func openDatabase(env environment, s config.Server, queryLogger *slog.Logger) (*database.DB, error) {
	target, err := config.ParseDatabaseURL(s.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if target.Kind != config.KindSQLite {
		return database.NewPostgres(target.URL, s.DatabaseTimeoutValue(), s.DatabaseMaxConnectionsValue(), queryLogger)
	}
	file := target.Path
	if file == "" {
		home, ok := env.lookup("HOME")
		if !ok || home == "" {
			if env.userHomeDir == nil {
				return nil, errors.New("server.database_url is sqlite: but HOME is not set; give sqlite:///ABSOLUTE/PATH")
			}
			var err error
			if home, err = env.userHomeDir(); err != nil {
				return nil, fmt.Errorf("server.database_url is sqlite: but %v; give sqlite:///ABSOLUTE/PATH", err)
			}
		}
		file = filepath.Join(home, "utena", "record.db")
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, fmt.Errorf("create the database directory: %w", err)
	}
	return database.NewSQLite(file, s.DatabaseTimeoutValue(), s.DatabaseMaxConnectionsValue(), queryLogger)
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
			s := cfg.Server
			oidcMode := s.Auth == config.AuthOIDC
			var token string
			if oidcMode {
				if err := noToken(env, path, pathErr); err != nil {
					return fail(exitcode.Usage, "%v", err)
				}
			} else {
				if pathErr != nil && !hasEnvToken {
					return fail(exitcode.Failure, "%v", pathErr)
				}
				var err error
				if token, err = serverToken(env, path, pathErr); err != nil {
					return fail(exitcode.Usage, "%v", err)
				}
			}

			logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: s.LogLevelValue()}))
			queryLogger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: s.DatabaseLogLevelValue()}))

			ctx := cmd.Context()
			var verifier *oidc.Verifier
			if oidcMode {
				var err error
				verifier, err = oidc.NewVerifier(ctx, oidc.Settings{Issuer: s.OIDCIssuer, Audience: s.OIDCAudience, Timeout: s.OIDCTimeoutValue()}, env.providerClient(), env.clock(), logger)
				if err != nil {
					return fail(exitcode.Failure, "%v", err)
				}
			}
			db, err := openDatabase(env, s, queryLogger)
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
			controllers := []server.Controller{
				health.NewController(health.NewService(db), logger),
				host.NewController(hosts, logger),
				roster.NewController(rosters, logger),
				repo.NewController(repos, logger),
				project.NewController(projects, logger),
				assignment.NewController(assignment.NewService(assignment.NewStore(db), hosts, rosters, projects), logger),
			}
			var auth server.Authenticator = server.NewTokenAuth(token)
			if oidcMode {
				auth = verifier
			}
			handler := server.NewAuthHandler(logger, auth, controllers...)
			if err := server.Run(ctx, ln, handler, s.ShutdownTimeoutValue(), logger); err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			return nil
		},
	}
	flagSettings.RegisterFlags(cmd.Flags())
	return cmd
}
