package main

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newServerBD(stderr io.Writer, env environment) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bd",
		Short: "Run bd serve for the utena server's work routes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fail := func(code int, format string, args ...any) error {
				printf(stderr, "utena: server bd: "+format+"\n", args...)
				return &exitCodeError{code: code}
			}
			loaded, err := readConfig(env)
			if err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			settings, err := workFrom(env, cmd.Flags(), loaded.cfg.Work)
			if err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			if err := settings.MissingServe(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			if err := settings.BDDirRefused(); err != nil {
				return fail(exitcode.Usage, "%v", err)
			}
			bdPath := ""
			if env.lookPath != nil {
				bdPath, _ = env.lookPath("bd")
			}
			var baseEnv []string
			if env.environ != nil {
				baseEnv = env.environ()
			}
			executor, err := bd.NewExec(bdPath, settings, baseEnv, env.dial)
			if err != nil {
				return fail(exitcode.Usage, "work: %v", err)
			}
			if env.sleep == nil {
				env.sleep = sleepContext
			}
			addr := executor.Addr()
			waited, err := executor.WaitForServer(cmd.Context(), env.sleep, func() {
				printf(stderr, "utena: server bd: waiting for the work database server at %s\n", addr)
			})
			if err != nil {
				if cmd.Context().Err() != nil {
					return fail(exitcode.Other, "stopped while waiting for the work database server at %s", addr)
				}
				return fail(exitcode.Other, "%v", err)
			}
			if waited {
				printf(stderr, "utena: server bd: the work database server answered at %s\n", addr)
			}
			if err := executor.Prepare(context.WithoutCancel(cmd.Context())); err != nil {
				return fail(exitcode.Other, "%v", err)
			}
			if err := config.EnsureWorkToken(settings.Dir); err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			argv := []string{bdPath, "serve", "--addr", settings.ServeAddr, "--auth-token-file", config.WorkTokenPath(settings.Dir)}
			if env.exec == nil {
				return fail(exitcode.Failure, "this build cannot start bd")
			}
			if err := env.exec(settings.Dir, bdPath, argv, executor.Env()); err != nil {
				return fail(exitcode.Other, "start bd serve: %v", err)
			}
			return nil
		},
	}
	var flagWork config.Work
	flagWork.RegisterFlags(cmd.Flags())
	return cmd
}
