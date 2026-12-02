package main

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/exitcode"
)

func newConfig(stderr io.Writer, env environment) *cobra.Command {
	group := &cobra.Command{Use: "config", Short: "Change this machine's utena config"}
	groupOnly(group, stderr)
	set := &cobra.Command{Use: "set", Short: "Set a config value"}
	groupOnly(set, stderr)
	set.AddCommand(newConfigSetServer(stderr, env))
	group.AddCommand(set)
	return group
}

func newConfigSetServer(stderr io.Writer, env environment) *cobra.Command {
	return &cobra.Command{
		Use:   "server URL",
		Short: "Point this machine at the record service",
		Args:  exactlyOne("URL"),
		RunE: func(cmd *cobra.Command, args []string) error {
			value, err := config.NormalizeServerURL(args[0])
			if err != nil {
				return err
			}
			path, err := config.Path(env.lookup, env.userConfigDir)
			if err != nil {
				printf(stderr, "utena-next: config set server: %v\n", err)
				return &exitCodeError{code: exitcode.Failure}
			}
			var cfg config.Config
			if _, err := config.Load(path, &cfg); err != nil {
				printf(stderr, "utena-next: config set server: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			cfg.Client.Server = value
			if err := config.Save(path, cfg); err != nil {
				printf(stderr, "utena-next: config set server: %s: %v\n", path, err)
				return &exitCodeError{code: exitcode.Failure}
			}
			return nil
		},
	}
}
