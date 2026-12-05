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
	"github.com/spf13/pflag"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/bd"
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
	"github.com/eleonorayaya/utena/internal/work"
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

func openDatabase(s config.Server, queryLogger *slog.Logger) (*database.DB, error) {
	if s.SQLite == "" {
		return database.NewPostgres(s.DatabaseURL, s.DatabaseTimeoutValue(), s.DatabaseMaxConnectionsValue(), queryLogger)
	}
	if err := os.MkdirAll(filepath.Dir(s.SQLite), 0o700); err != nil {
		return nil, fmt.Errorf("create the database directory: %w", err)
	}
	return database.NewSQLite(s.SQLite, s.DatabaseTimeoutValue(), s.DatabaseMaxConnectionsValue(), queryLogger)
}

func newServer(stderr io.Writer, env environment) *cobra.Command {
	var flagSettings config.Server
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Run the utena server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fail := func(code int, format string, args ...any) error {
				printf(stderr, "utena: server: "+format+"\n", args...)
				return &exitCodeError{code: code}
			}

			loaded, err := readConfig(env)
			if err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			cfg, path, pathErr := loaded.cfg, loaded.path, loaded.pathErr
			_, hasEnvToken := env.lookup(config.EnvToken)
			cfg.Server.ApplyEnv(env.lookup)
			cfg.Server.ApplyFlags(cmd.Flags())
			if err := cfg.Server.Validate(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			workSettings, err := workFrom(env, cmd.Flags(), cfg.Work)
			if err != nil {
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
			db, err := openDatabase(s, queryLogger)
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
			bdPath := ""
			if env.lookPath != nil {
				bdPath, _ = env.lookPath("bd")
			}
			var baseEnv []string
			if env.environ != nil {
				baseEnv = env.environ()
			}
			executor, err := bd.NewExec(bdPath, workSettings, baseEnv, env.dial)
			if err != nil {
				return fail(exitcode.Usage, "work: %v", err)
			}
			workClient := work.NewClient(executor, workSettings.TimeoutValue())
			projects := project.NewService(project.NewStore(db), hosts, repos, workClient)
			assignments := assignment.NewService(assignment.NewStore(db), hosts, rosters, projects, workClient)
			controllers := []server.Controller{
				health.NewController(health.NewService(db), logger),
				host.NewController(hosts, logger),
				roster.NewController(rosters, logger),
				repo.NewController(repos, logger),
				project.NewController(projects, logger),
				assignment.NewController(assignments, logger),
				assignment.NewWorkController(assignments, logger),
			}
			var auth server.Authenticator = server.NewTokenAuth(token)
			if oidcMode {
				auth = verifier
				if login := loginController(s, logger); login != nil {
					controllers = append(controllers, login)
				}
			}
			handler := server.NewAuthHandler(logger, auth, controllers...)
			if err := server.Run(ctx, ln, handler, s.ShutdownTimeoutValue(), logger); err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			return nil
		},
	}
	flagSettings.RegisterFlags(cmd.Flags())
	var flagWork config.Work
	flagWork.RegisterFlags(cmd.Flags())
	cmd.AddCommand(newServerBD(stderr, env))
	return cmd
}

func loginController(s config.Server, logger *slog.Logger) *oidc.Controller {
	c, err := oidc.NewController(api.ResourceMetadata{
		Resource:               s.OIDCAudience,
		AuthorizationServers:   []string{s.OIDCIssuer},
		BearerMethodsSupported: []string{"header"},
		UtenaClientID:          &s.OIDCClientID,
	}, logger)
	if err != nil {
		logger.Warn("login information is not published: server.oidc_audience is not an absolute http or https URL", "error", err)
		return nil
	}
	return c
}

type loadedConfig struct {
	cfg     config.Config
	path    string
	pathErr error
}

func readConfig(env environment) (loadedConfig, error) {
	l := loadedConfig{}
	l.path, l.pathErr = config.Path(env.lookup, env.userConfigDir)
	l.cfg.Server.Defaults()
	l.cfg.Work.Defaults()
	if l.pathErr == nil {
		if _, err := config.Load(l.path, &l.cfg); err != nil {
			return l, fmt.Errorf("%s: %v", l.path, err)
		}
	}
	return l, nil
}

func workFrom(env environment, flags *pflag.FlagSet, w config.Work) (config.Work, error) {
	w.ApplyEnv(env.lookup)
	w.ApplyFlags(flags)
	if err := w.Validate(); err != nil {
		return config.Work{}, err
	}
	return resolveWork(env, w)
}

func resolveWork(env environment, w config.Work) (config.Work, error) {
	if !w.NeedsHome() {
		return w.Resolve(""), nil
	}
	if env.userHomeDir == nil {
		return config.Work{}, errors.New("work: find home directory: no lookup available; set work.dir and work.shared_dir")
	}
	home, err := env.userHomeDir()
	if err != nil {
		return config.Work{}, fmt.Errorf("work: find home directory: %v; set work.dir and work.shared_dir", err)
	}
	return w.Resolve(home), nil
}
