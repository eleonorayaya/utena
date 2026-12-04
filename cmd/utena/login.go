package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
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

const wellKnownSuffix = "/.well-known/oauth-protected-resource"

func loginRejected(server string) string {
	return fmt.Sprintf("the server at %s publishes no login information: it uses a shared token, is an older utena, or its server.oidc_audience is not a URL on this server", server)
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func discoverLogin(ctx context.Context, cfg config.Client, port int) (session.Params, error) {
	if cfg.Server == "" {
		return session.Params{}, &codedError{code: exitcode.Other, msg: api.ErrNoServer.Error()}
	}
	if err := api.CheckServerURL(cfg.Server); err != nil {
		return session.Params{}, &codedError{code: exitcode.Usage, msg: err.Error()}
	}
	u, err := url.Parse(cfg.Server)
	if err != nil {
		return session.Params{}, &codedError{code: exitcode.Usage, msg: err.Error()}
	}
	serverOrigin, err := config.OriginOf(u)
	if err != nil {
		return session.Params{}, &codedError{code: exitcode.Usage, msg: err.Error()}
	}
	client := api.NewClientRejecting(u.Scheme+"://"+u.Host, &http.Client{CheckRedirect: refuseRedirect}, cfg.TimeoutValue(), loginRejected(cfg.Server))
	doc, err := client.ResourceMetadata(ctx, api.WellKnownPath(cfg.Server))
	if prefix := strings.TrimSuffix(u.EscapedPath(), "/"); err != nil && prefix != "" {
		var apiErr *api.Error
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusNotFound) {
			doc, err = client.ResourceMetadata(ctx, prefix+wellKnownSuffix)
		}
	}
	if err != nil {
		var apiErr *api.Error
		switch {
		case errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized:
			return session.Params{}, &codedError{code: exitcode.Other, msg: apiErr.Message}
		case errors.As(err, &apiErr):
			return session.Params{}, &codedError{code: exitcode.Other, msg: fmt.Sprintf("the server at %s answered %d for its login information", cfg.Server, apiErr.Status)}
		}
		return session.Params{}, &codedError{code: exitcode.Other, msg: fmt.Sprintf("read the login information of %s: %v", cfg.Server, err)}
	}
	resourceOrigin, err := config.Origin(doc.Resource)
	if err != nil || resourceOrigin != serverOrigin {
		return session.Params{}, &codedError{code: exitcode.Other, msg: fmt.Sprintf("the server names itself %s, not %s", doc.Resource, cfg.Server)}
	}
	if len(doc.AuthorizationServers) != 1 {
		return session.Params{}, &codedError{code: exitcode.Other, msg: fmt.Sprintf("the server sent a bad authorization_servers: want exactly one, got %d", len(doc.AuthorizationServers))}
	}
	issuer := doc.AuthorizationServers[0]
	if err := config.ValidateIssuer(issuer); err != nil {
		return session.Params{}, &codedError{code: exitcode.Other, msg: fmt.Sprintf("the server sent a bad authorization_servers entry: %v", err)}
	}
	clientID := config.DefaultOIDCClientID
	if doc.UtenaClientID != nil {
		if *doc.UtenaClientID == "" {
			return session.Params{}, &codedError{code: exitcode.Other, msg: "the server sent a bad utena_client_id: must not be empty"}
		}
		clientID = *doc.UtenaClientID
	}
	return session.Params{Issuer: issuer, Audience: doc.Resource, ClientID: clientID, Port: port}, nil
}

func newLogin(stderr io.Writer, env environment) *cobra.Command {
	var port int
	cmd := &cobra.Command{
		Use:   "login [--port N]",
		Short: "Log in to the utena server, through the OIDC provider it names",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := config.ValidatePort(port); err != nil {
				return exitWith(stderr, exitcode.Usage, "login: --port: %v", err)
			}
			cfg, path, err := loadClientConfig(env)
			if err != nil {
				return printCoded(stderr, "login", err)
			}
			params, err := discoverLogin(cmd.Context(), cfg, port)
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
			if _, err := login.Run(cmd.Context(), params); err != nil {
				var loginErr *session.Error
				if errors.As(err, &loginErr) {
					return exitWith(stderr, loginErr.Code, "login: %s", loginErr.Msg)
				}
				return exitWith(stderr, exitcode.Failure, "login: %v", err)
			}
			return nil
		},
	}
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
