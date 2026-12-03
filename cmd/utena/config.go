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
	set.AddCommand(newConfigSetServer(stderr, env), newConfigSetHost(stderr, env), newConfigSetWork(stderr, env), newConfigSetToken(stderr, env))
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
		Short: "Name this machine's own host entry on the utena server",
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

func newConfigSetWork(stderr io.Writer, env environment) *cobra.Command {
	var sharedDir string
	var port int
	cmd := &cobra.Command{
		Use:   "work [DIR] [--shared-dir DIR] [--port PORT]",
		Short: "Override where bd keeps its database and which Dolt server it uses",
		Long: `Override the work settings. Without them utena uses ~/utena/work for the bd project,
~/utena/work-server for the shared Dolt server's files and port 31411 (not 3308, the usual
bd server port, which utena avoids). A value given here wins; one left out keeps its value.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errors.New("at most one DIR is allowed")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !cmd.Flags().Changed("shared-dir") && !cmd.Flags().Changed("port") {
				return errors.New("give DIR or a flag")
			}
			given := config.Work{}
			if len(args) == 1 {
				given.Dir = args[0]
				if args[0] == "" {
					return errors.New("DIR must be an absolute path")
				}
			}
			if cmd.Flags().Changed("shared-dir") {
				given.SharedDir = sharedDir
				if sharedDir == "" {
					return errors.New("--shared-dir must be an absolute path")
				}
			}
			if cmd.Flags().Changed("port") {
				if err := config.ValidatePort(port); err != nil {
					return err
				}
				given.Port = port
			}
			if err := given.Validate(); err != nil {
				return err
			}
			path, err := config.Path(env.lookup, env.userConfigDir)
			if err != nil {
				printf(stderr, "utena: config set work: %v\n", err)
				return &exitCodeError{code: exitcode.Failure}
			}
			var cfg config.Config
			if _, err := config.Load(path, &cfg); err != nil {
				printf(stderr, "utena: config set work: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			if given.Dir != "" {
				cfg.Work.Dir = given.Dir
			}
			if given.SharedDir != "" {
				cfg.Work.SharedDir = given.SharedDir
			}
			if given.Port != 0 {
				cfg.Work.Port = given.Port
			}
			if err := config.Save(path, cfg); err != nil {
				printf(stderr, "utena: config set work: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&sharedDir, "shared-dir", "", "the directory of the shared Dolt server (absolute)")
	cmd.Flags().IntVar(&port, "port", 0, "the port of the shared Dolt server (1 to 65535)")
	return cmd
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
