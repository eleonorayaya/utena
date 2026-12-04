package main

import (
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newConfig(stderr io.Writer, env environment) *cobra.Command {
	group := &cobra.Command{Use: "config", Short: "Change this machine's utena config"}
	groupOnly(group, stderr)
	set := &cobra.Command{Use: "set", Short: "Set a config value"}
	groupOnly(set, stderr)
	set.AddCommand(newConfigSetServer(stderr, env), newConfigSetHost(stderr, env), newConfigSetToken(stderr, env))
	group.AddCommand(set)
	return group
}

func newConfigSetServer(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "server URL",
		Short: "Point this machine at the utena server",
		Args:  exactlyOne("URL"),
		RunE: func(cmd *cobra.Command, args []string) error {
			value, err := config.NormalizeServerURL(args[0])
			if err != nil {
				return err
			}
			path, err := config.Path(env.lookup, env.userConfigDir)
			if err != nil {
				printf(stderr, "utena: config set server: %v\n", err)
				return &exitCodeError{code: exitcode.Failure}
			}
			var cfg config.Config
			if _, err := config.Load(path, &cfg); err != nil {
				printf(stderr, "utena: config set server: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			cfg.Client.Server = value
			if err := config.Save(path, cfg); err != nil {
				printf(stderr, "utena: config set server: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			return nil
		},
	}
}

func newConfigSetHost(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "host NAME",
		Short: "Name this machine's own host row on the utena server",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := api.ValidateHostName(args[0]); err != nil {
				return err
			}
			path, err := config.Path(env.lookup, env.userConfigDir)
			if err != nil {
				printf(stderr, "utena: config set host: %v\n", err)
				return &exitCodeError{code: exitcode.Failure}
			}
			var cfg config.Config
			if _, err := config.Load(path, &cfg); err != nil {
				printf(stderr, "utena: config set host: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			cfg.Client.Host = args[0]
			if err := config.Save(path, cfg); err != nil {
				printf(stderr, "utena: config set host: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			return nil
		},
	}
}

func newConfigSetToken(stderr io.Writer, env environment) *cobra.Command {
	fail := func(code int, format string, args ...any) error {
		printf(stderr, "utena: config set token: "+format+"\n", args...)
		return &exitCodeError{code: code}
	}
	return &cobra.Command{
		Use:   "token",
		Short: "Set the utena server token, read from standard input",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return errors.New("the token is read from standard input, not given as an argument")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if env.stdin == nil {
				return fail(exitcode.Usage, "no standard input")
			}
			data, err := io.ReadAll(io.LimitReader(env.stdin, 1<<16))
			if err != nil {
				return fail(exitcode.Failure, "read standard input: %v", err)
			}
			token, err := config.ParseToken(string(data))
			if err != nil {
				return fail(exitcode.Usage, "the token %v", err)
			}
			path, err := config.Path(env.lookup, env.userConfigDir)
			if err != nil {
				return fail(exitcode.Failure, "%v", err)
			}
			if err := config.SaveToken(path, token); err != nil {
				return fail(exitcode.Failure, "%s: %v", config.TokenPath(path), err)
			}
			return nil
		},
	}
}
