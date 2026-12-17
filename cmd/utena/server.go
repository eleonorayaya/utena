package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/dirobjects"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/health"
	"github.com/eleonorayaya/utena/internal/host"
	agentid "github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/oidc"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/s3objects"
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
			if err := workSettings.MissingServe(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			artifactSettings, err := artifactsFrom(env, cmd.Flags(), cfg.Artifacts)
			if err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			workAPI, err := bd.NewAPI(workSettings, nil)
			if err != nil {
				return fail(exitcode.Usage, "work: %v", err)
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

			objects, err := openArtifacts(artifactSettings)
			if err != nil {
				return fail(exitcode.Failure, "%v", err)
			}

			ln, err := net.Listen("tcp", s.Listen)
			if err != nil {
				return fail(exitcode.Failure, "listen: %v", err)
			}
			hosts := host.NewService(host.NewStore(db))
			repos := repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db))
			signer, err := identitySigner(s, logger)
			if err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			rosters := roster.NewService(roster.NewStore(db), hosts).WithIdentity(signer)
			workClient := work.NewClient(workAPI, workSettings.TimeoutValue())
			handedOver, err := grant.NewStore(db).HandedOver(ctx)
			if err != nil {
				return fail(exitcode.Failure, "grants: %v", err)
			}
			if handedOver != "" {
				workClient.WithOwnerAlias(handedOver)
			}
			// The client is fully set up before anything else reads through it.
			people := person.NewService(person.NewStore(db), func() time.Time { return time.Now().UTC() })
			workClient.WithNames(person.NameLookup(people))
			go func() {
				warnCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				warnOpenSignOffs(warnCtx, logger, workClient)
			}()
			grantStore := grant.NewStore(db)
			checker := grant.NewChecker(grantStore, grant.Mode(s.Permissions), logger)
			projects := project.NewService(project.NewStore(db), hosts, repos, workClient, grantStore)
			bdPath := ""
			if env.lookPath != nil {
				bdPath, _ = env.lookPath("bd")
			}
			var baseEnv []string
			if env.environ != nil {
				baseEnv = env.environ()
			}
			prefixRunner, err := bd.NewExec(bdPath, workSettings, baseEnv, env.dial)
			if err != nil {
				return fail(exitcode.Usage, "work: %v", err)
			}
			projects.WithPrefixRegistrar(func(ctx context.Context, prefixes []string) error {
				_, err := prefixRunner.Run(ctx, "owner", []string{"config", "set", "allowed_prefixes", strings.Join(prefixes, ",")})
				return err
			})
			workClient.WithGoalIDs(projects.NextGoalID)
			assignments := assignment.NewService(assignment.NewStore(db), hosts, rosters, projects, workClient, people, grantStore, checker).WithLogger(logger).WithAgentTokens(agentid.Mode(s.AgentTokens))
			artifacts := artifact.NewService(artifact.NewStore(db), objects, assignments, artifactSettings.MaxSizeValue(), grantStore)
			assignments.WithArtifacts(artifacts)
			grants := grant.NewService(grantStore, rosters, func() time.Time { return time.Now().UTC() }).WithProjects(assignments.ProjectsOf)
			controllers := []server.Controller{
				health.NewController(health.NewService(health.Database(db), health.Check{Name: "work", Probe: workAPI}, health.Check{Name: "artifacts", Probe: artifacts}), logger),
				host.NewController(hosts, logger),
				roster.NewController(rosters, logger),
				repo.NewController(repos, logger),
				project.NewController(projects, assignments.ActorOf, logger),
				assignment.NewController(assignments, logger),
				assignment.NewWorkController(assignments, logger),
				assignment.NewWhoamiController(assignments, logger),
				artifact.NewController(artifacts, logger),
				grant.NewController(grants, assignments.Actor, assignments.GrantCheck, logger),
			}
			var auth server.Authenticator = server.NewTokenAuth(token)
			if oidcMode {
				auth = verifier
				if login := loginController(s, logger); login != nil {
					controllers = append(controllers, login)
				}
			}
			if n, err := rosters.WithoutSession(ctx); err != nil {
				return fail(exitcode.Failure, "agents: %v", err)
			} else {
				logger.Info("agent tokens", "mode", s.AgentTokens, "agents_without_session", n)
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
	var flagArtifacts config.Artifacts
	flagArtifacts.RegisterFlags(cmd.Flags())
	bd := newServerBD(stderr, env)
	bd.Hidden = true
	cmd.AddCommand(bd, newServerHandOver(stderr, env), newServerMigrateSignOffs(stderr, env), newServerRenamePerson(stderr, env))
	return cmd
}

// identitySigner makes the signer of agent tokens. Without server.identity_key (log mode only, Validate
// refuses enforce without it) the key is random, so tokens end with the process.
func identitySigner(s config.Server, logger *slog.Logger) (*agentid.Signer, error) {
	key := s.IdentityKey
	if key == "" {
		var err error
		if key, err = agentid.RandomKey(); err != nil {
			return nil, fmt.Errorf("identity key: %w", err)
		}
		logger.Warn("server.identity_key is not set: agent tokens end when the server restarts")
	}
	return agentid.NewSigner(key), nil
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
	l.cfg.Artifacts.Defaults()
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

func artifactsFrom(env environment, flags *pflag.FlagSet, a config.Artifacts) (config.Artifacts, error) {
	a.ApplyEnv(env.lookup)
	a.ApplyFlags(flags)
	if err := a.Validate(); err != nil {
		return config.Artifacts{}, err
	}
	if !a.NeedsHome() {
		return a, nil
	}
	if env.userHomeDir == nil {
		return config.Artifacts{}, errors.New("artifacts: find home directory: no lookup available; set artifacts.dir")
	}
	home, err := env.userHomeDir()
	if err != nil {
		return config.Artifacts{}, fmt.Errorf("artifacts: find home directory: %v; set artifacts.dir", err)
	}
	return a.Resolve(home), nil
}

func openArtifacts(a config.Artifacts) (artifact.Objects, error) {
	if a.Store == config.ArtifactsS3 {
		return s3objects.New(a, http.DefaultTransport)
	}
	return dirobjects.New(a.Dir)
}
