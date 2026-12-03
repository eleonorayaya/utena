package main

import (
	"errors"
	"io"
	"os/exec"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/session"
)

func openBrowser(target string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func newLogin(stderr io.Writer, env environment) *cobra.Command {
	var issuer, audience, clientID string
	var port int
	cmd := &cobra.Command{
		Use:   "login [--issuer URL] [--audience URL] [--client-id ID] [--port N]",
		Short: "Log in to a record service behind an OIDC provider",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !cmd.Flags().Changed("issuer") {
				issuer, _ = env.lookup(config.EnvOIDCIssuer)
			}
			if !cmd.Flags().Changed("audience") {
				audience, _ = env.lookup(config.EnvOIDCAudience)
			}
			if issuer == "" {
				return exitWith(stderr, exitcode.Usage, "login: --issuer or %s is required", config.EnvOIDCIssuer)
			}
			if err := config.ValidateIssuer(issuer); err != nil {
				return exitWith(stderr, exitcode.Usage, "login: --issuer %v", err)
			}
			if err := config.ValidateAudience(audience); err != nil {
				return exitWith(stderr, exitcode.Usage, "login: --audience or %s %v", config.EnvOIDCAudience, err)
			}
			if clientID == "" {
				return exitWith(stderr, exitcode.Usage, "login: --client-id must not be empty")
			}
			if err := config.ValidatePort(port); err != nil {
				return exitWith(stderr, exitcode.Usage, "login: --port: %v", err)
			}
			cfg, path, err := loadClientConfig(env)
			if err != nil {
				return printCoded(stderr, "login", err)
			}
			login := session.NewLogin(session.NewStore(config.SessionPath(path)), env.providerClient(), cfg.TimeoutValue(), session.Console{
				In:   env.stdin,
				Out:  stderr,
				Open: env.openURL,
				Wait: env.loginWaitValue(),
				Now:  env.clock(),
			})
			if _, err := login.Run(cmd.Context(), session.Params{Issuer: issuer, Audience: audience, ClientID: clientID, Port: port}); err != nil {
				var loginErr *session.Error
				if errors.As(err, &loginErr) {
					return exitWith(stderr, loginErr.Code, "login: %s", loginErr.Msg)
				}
				return exitWith(stderr, exitcode.Failure, "login: %v", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&issuer, "issuer", "", "the OIDC issuer URL (default: UTENA_OIDC_ISSUER)")
	cmd.Flags().StringVar(&audience, "audience", "", "the record service's audience URL (default: UTENA_OIDC_AUDIENCE)")
	cmd.Flags().StringVar(&clientID, "client-id", config.LoginClientID, "the OIDC client ID")
	cmd.Flags().IntVar(&port, "port", config.LoginPort, "the loopback port for the login redirect")
	return cmd
}

func newLogout(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove this machine's login session",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			cfg, path, err := loadClientConfig(env)
			if err != nil {
				return printCoded(stderr, "logout", err)
			}
			store := session.NewStore(config.SessionPath(path))
			unlock, err := store.Lock(cfg.TimeoutValue())
			if err != nil {
				return exitWith(stderr, exitcode.Other, "logout: %v", err)
			}
			defer unlock()
			if err := store.Remove(); err != nil {
				return exitWith(stderr, exitcode.Failure, "logout: %v", err)
			}
			return nil
		},
	}
}
