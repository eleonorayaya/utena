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
)

func exitWith(w io.Writer, code int, format string, args ...any) error {
	printf(w, "utena: "+format+"\n", args...)
	return &exitCodeError{code: code}
}

type recordConn struct {
	api *api.Client
	cfg config.Client
}

func openRecord(stderr io.Writer, env environment, prefix string) (recordConn, error) {
	path, err := config.Path(env.lookup, env.userConfigDir)
	if err != nil {
		return recordConn{}, exitWith(stderr, exitcode.Other, "%s: %v", prefix, err)
	}
	var cfg config.Config
	cfg.Client.Defaults()
	if _, err := config.Load(path, &cfg); err != nil {
		return recordConn{}, exitWith(stderr, exitcode.Other, "%s: %s: %v", prefix, path, err)
	}
	cfg.Client.ApplyEnv(env.lookup)
	if err := cfg.Client.Validate(); err != nil {
		return recordConn{}, exitWith(stderr, exitcode.Usage, "%s: %v", prefix, err)
	}
	if cfg.Client.Server == "" {
		return recordConn{}, exitWith(stderr, exitcode.Other, "%s: %v", prefix, api.ErrNoServer)
	}
	return recordConn{api: api.NewClient(cfg.Client.Server, http.DefaultClient, cfg.Client.TimeoutValue()), cfg: cfg.Client}, nil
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
	name := *value
	if err := api.ValidateHostName(name); err != nil {
		return exitWith(l.stderr, exitcode.Usage, "%s: %v", prefix, err)
	}
	rec, err := openRecord(l.stderr, l.env, prefix)
	if err != nil {
		return err
	}
	host, err := rec.api.GetHost(ctx, name)
	switch {
	case err == nil:
		*value = host.Endpoint
		return nil
	case notFound(err):
		return exitWith(l.stderr, exitcode.Usage, "%s: no host named %q; add it with host add", prefix, name)
	default:
		return exitWith(l.stderr, exitcode.Other, "%s: look up host %s: %v", prefix, name, err)
	}
}

func hostError(prefix string, err error) string {
	return fmt.Sprintf("%s: %v", prefix, err)
}
