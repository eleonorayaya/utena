package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/session"
)

func exitWith(w io.Writer, code int, format string, args ...any) error {
	printf(w, "utena: "+format+"\n", args...)
	return &exitCodeError{code: code}
}

type utenaConn struct {
	api *api.Client
	cfg config.Client
}

type codedError struct {
	code int
	msg  string
}

func (e *codedError) Error() string { return e.msg }

func (e *codedError) ExitCode() int { return e.code }

func printCoded(w io.Writer, prefix string, err error) error {
	var coded *codedError
	if errors.As(err, &coded) {
		return exitWith(w, coded.code, "%s: %s", prefix, coded.msg)
	}
	return exitWith(w, exitcode.Other, "%s: %v", prefix, err)
}

func buildUtenaClient(env environment, path string, cfg config.Client) (*api.Client, error) {
	if cfg.Server == "" {
		return api.NewClient("", http.DefaultClient, cfg.TimeoutValue()).WithTransferTimeout(cfg.TransferTimeoutValue()), nil
	}
	if err := api.CheckServerURL(cfg.Server); err != nil {
		return nil, err
	}
	store := session.NewStore(config.SessionPath(path))
	sess, hasSession, err := store.Read()
	if err != nil {
		return nil, &codedError{code: exitcode.Other, msg: err.Error()}
	}
	if hasSession {
		serverOrigin, err := config.Origin(cfg.Server)
		if err != nil {
			return nil, err
		}
		audienceOrigin, err := config.Origin(sess.Audience)
		if err != nil {
			return nil, &codedError{code: exitcode.Other, msg: (&session.FileError{Path: store.Path(), Err: err}).Error()}
		}
		if serverOrigin == audienceOrigin {
			refresher := session.NewRefresher(store, env.providerClient(), env.clock(), cfg.TimeoutValue())
			httpClient := &http.Client{Transport: session.NewTransport(refresher, serverOrigin, http.DefaultTransport)}
			return api.NewClientRejecting(cfg.Server, httpClient, cfg.TimeoutValue(), session.ErrExpired.Error()).WithTransferTimeout(cfg.TransferTimeoutValue()), nil
		}
	}
	token, err := config.LoadToken(env.lookup, path)
	if errors.Is(err, config.ErrNoToken) {
		if hasSession {
			return nil, errors.New(api.ErrNoToken.Error() + " or run utena login for " + cfg.Server)
		}
		return nil, api.ErrNoToken
	}
	if err != nil {
		return nil, err
	}
	httpClient, err := api.NewTokenClient(cfg.Server, token, http.DefaultTransport)
	if err != nil {
		return nil, err
	}
	return api.NewClient(cfg.Server, httpClient, cfg.TimeoutValue()).WithTransferTimeout(cfg.TransferTimeoutValue()), nil
}

func loadClientConfig(env environment) (config.Client, string, error) {
	path, err := config.Path(env.lookup, env.userConfigDir)
	if err != nil {
		return config.Client{}, "", &codedError{code: exitcode.Other, msg: err.Error()}
	}
	var cfg config.Config
	cfg.Client.Defaults()
	if _, err := config.Load(path, &cfg); err != nil {
		return config.Client{}, "", &codedError{code: exitcode.Other, msg: fmt.Sprintf("%s: %v", path, err)}
	}
	cfg.Client.ApplyEnv(env.lookup)
	if err := cfg.Client.Validate(); err != nil {
		return config.Client{}, "", &codedError{code: exitcode.Usage, msg: err.Error()}
	}
	return cfg.Client, path, nil
}

func loadUtena(env environment) (utenaConn, error) {
	cfg, path, err := loadClientConfig(env)
	if err != nil {
		return utenaConn{}, err
	}
	if cfg.Server == "" {
		return utenaConn{}, &codedError{code: exitcode.Other, msg: api.ErrNoServer.Error()}
	}
	client, err := buildUtenaClient(env, path, cfg)
	if err != nil {
		var coded *codedError
		if errors.As(err, &coded) {
			return utenaConn{}, coded
		}
		return utenaConn{}, &codedError{code: exitcode.Usage, msg: err.Error()}
	}
	return utenaConn{api: client, cfg: cfg}, nil
}

func openUtena(stderr io.Writer, env environment, prefix string) (utenaConn, error) {
	conn, err := loadUtena(env)
	if err != nil {
		return utenaConn{}, printCoded(stderr, prefix, err)
	}
	return conn, nil
}

func refusal(err error) bool {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.Category == apperror.NotFound || apiErr.Category == apperror.Conflict
}

func notFound(err error) bool {
	var apiErr *api.Error
	return errors.As(err, &apiErr) && apiErr.Category == apperror.NotFound
}

type hostLookup struct {
	stderr io.Writer
	env    environment
}

func (l hostLookup) resolve(ctx context.Context, cmd *cobra.Command, flag string, value *string) error {
	if !cmd.Flags().Changed(flag) {
		return nil
	}
	prefix := "-S"
	if flag != "S" {
		prefix = "--" + flag
	}
	endpoint, err := l.endpoint(ctx, *value)
	if err != nil {
		return printCoded(l.stderr, prefix, err)
	}
	*value = endpoint
	return nil
}

func (l hostLookup) resolveNamed(ctx context.Context, cmd *cobra.Command, flag string, value *string) (string, error) {
	if !cmd.Flags().Changed(flag) {
		return "", nil
	}
	name := *value
	if err := l.resolve(ctx, cmd, flag, value); err != nil {
		return "", err
	}
	return name, nil
}

func (l hostLookup) ownHost() (string, error) {
	cfg, _, err := loadClientConfig(l.env)
	if err != nil {
		return "", printCoded(l.stderr, "client.host", err)
	}
	return cfg.Host, nil
}

func (l hostLookup) rowHost(ctx context.Context, cmd *cobra.Command, flag string, value *string) (string, error) {
	name, err := l.resolveNamed(ctx, cmd, flag, value)
	if err != nil || name != "" {
		return name, err
	}
	own, err := l.ownHost()
	if err != nil {
		return "", err
	}
	if own == "" {
		return "", exitWith(l.stderr, exitcode.Usage, "no host for the workspace: pass -S HOST or run utena config set host NAME")
	}
	return own, nil
}

func (l hostLookup) hereEndpoint(ctx context.Context, cmd *cobra.Command, flag string, value *string) (string, error) {
	if cmd.Flags().Changed(flag) {
		if err := l.resolve(ctx, cmd, flag, value); err != nil {
			return "", err
		}
		return *value, nil
	}
	cfg, _, err := loadClientConfig(l.env)
	if err != nil || cfg.Host == "" {
		return "", nil
	}
	endpoint, err := l.endpoint(ctx, cfg.Host)
	if err != nil {
		return "", nil
	}
	return endpoint, nil
}

func (l hostLookup) endpoint(ctx context.Context, name string) (string, error) {
	if err := api.ValidateHostName(name); err != nil {
		return "", &codedError{code: exitcode.Usage, msg: err.Error()}
	}
	conn, err := loadUtena(l.env)
	if err != nil {
		return "", err
	}
	host, err := conn.api.GetHost(ctx, name)
	switch {
	case err == nil:
		return host.Endpoint, nil
	case notFound(err):
		return "", &codedError{code: exitcode.Usage, msg: fmt.Sprintf("no host named %q; add it with host add", name)}
	default:
		return "", &codedError{code: exitcode.Other, msg: fmt.Sprintf("look up host %s: %v", name, err)}
	}
}

func hostError(prefix string, err error) string {
	return fmt.Sprintf("%s: %v", prefix, err)
}
