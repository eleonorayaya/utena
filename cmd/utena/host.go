package main

import (
	"errors"
	"io"
	"sync"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/rex"
)

func newHost(stderr io.Writer, client *rex.Client, env environment) *cobra.Command {
	group := &cobra.Command{Use: "host", Short: "Add, list and remove hosts on the utena server"}
	groupOnly(group, stderr)
	group.AddCommand(newHostNew(stderr, client, env), renamedCommand(func() *cobra.Command { return newHostNew(stderr, client, env) }, "add", "host add", "host new"), newHostLs(stderr, client, env), newHostRm(stderr, env))
	return group
}

func newHostNew(stderr io.Writer, client *rex.Client, env environment) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "new NAME ENDPOINT",
		Short: "Add a host, installing Rex on it first when ENDPOINT is ssh://",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return errors.New("exactly NAME and ENDPOINT are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name, endpoint := args[0], args[1]
			if err := api.ValidateHostName(name); err != nil {
				return exitWith(stderr, exitcode.Usage, "host new: %v", err)
			}
			if err := api.ValidateEndpoint(endpoint); err != nil {
				return exitWith(stderr, exitcode.Usage, "host new: %v", err)
			}
			conn, err := openUtena(stderr, env, "host new")
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			_, err = conn.api.GetHost(ctx, name)
			switch {
			case err == nil:
				return exitWith(stderr, exitcode.Failure, "host new: host %s already exists", name)
			case !notFound(err):
				return exitWith(stderr, exitcode.Other, "%s", hostError("host new", err))
			}
			if api.IsSSH(endpoint) {
				if err := client.InstallHost(ctx, endpoint, name, yes, env.stdin, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
					return exitWith(stderr, exitcode.Other, "host new: install: %v", err)
				}
			}
			if _, err := conn.api.AddHost(ctx, name, endpoint); err != nil {
				code := exitcode.Other
				if refusal(err) {
					code = exitcode.Failure
				}
				if forbidden(err) {
					code = exitcode.Forbidden
				}
				return exitWith(stderr, code, "%s", hostError("host new", err))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "approve every change Rex asks about on the machine")
	return cmd
}

type hostRow struct {
	Name      string `json:"name"`
	Endpoint  string `json:"endpoint"`
	Reachable bool   `json:"reachable"`
}

func newHostLs(stderr io.Writer, client *rex.Client, env environment) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List hosts and whether Rex answers on them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			conn, err := openUtena(stderr, env, "host ls")
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			hosts, err := conn.api.ListHosts(ctx)
			if err != nil {
				return exitWith(stderr, exitcode.Other, "%s", hostError("host ls", err))
			}
			reachable := make([]bool, len(hosts))
			var wg sync.WaitGroup
			for i, h := range hosts {
				wg.Add(1)
				go func() {
					defer wg.Done()
					reachable[i] = client.Probe(ctx, h.Endpoint, conn.cfg.ProbeTimeoutValue()) == nil
				}()
			}
			wg.Wait()
			out := cmd.OutOrStdout()
			rows := make([]hostRow, 0, len(hosts))
			table := make([][]string, 0, len(hosts))
			for i, h := range hosts {
				rows = append(rows, hostRow{Name: h.Name, Endpoint: h.Endpoint, Reachable: reachable[i]})
				status := "not reachable"
				if reachable[i] {
					status = "reachable"
				}
				table = append(table, []string{h.Name, h.Endpoint, status})
			}
			if asJSON {
				printJSON(out, map[string]any{"hosts": rows})
				return nil
			}
			printTable(out, []string{"NAME", "ENDPOINT", "STATUS"}, table)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}

func newHostRm(stderr io.Writer, env environment) *cobra.Command {
	return markDestructive(&cobra.Command{
		Use:   "rm NAME",
		Short: "Remove a host from the utena server",
		Args:  exactlyOne("NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := api.ValidateHostName(args[0]); err != nil {
				return exitWith(stderr, exitcode.Usage, "host rm: %v", err)
			}
			conn, err := openUtena(stderr, env, "host rm")
			if err != nil {
				return err
			}
			if err := conn.api.RemoveHost(cmd.Context(), args[0]); err != nil {
				code := exitcode.Other
				if refusal(err) {
					code = exitcode.Failure
				}
				if forbidden(err) {
					code = exitcode.Forbidden
				}
				return exitWith(stderr, code, "%s", hostError("host rm", err))
			}
			return nil
		},
	})
}
