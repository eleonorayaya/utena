package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/exitcode"
)

// legacyTarget holds the old spellings of a target: -w WS and -S HOST. Both stay
// accepted for one release (hidden, with a warning) next to the positional WS or WS.NAME.
type legacyTarget struct {
	ws     string
	server string
}

func addLegacyTarget(cmd *cobra.Command, lt *legacyTarget) {
	cmd.Flags().StringVarP(&lt.ws, "w", "w", "", "renamed: the WS or WS.NAME operand")
	cmd.Flags().StringVarP(&lt.server, "S", "S", "", "no longer needed: the utena server knows each workspace's host")
	_ = cmd.Flags().MarkHidden("w")
	_ = cmd.Flags().MarkHidden("S")
}

// addLegacyServer is addLegacyTarget for a command whose target was always an operand.
func addLegacyServer(cmd *cobra.Command, lt *legacyTarget) {
	cmd.Flags().StringVarP(&lt.server, "S", "S", "", "no longer needed: the utena server knows each workspace's host")
	_ = cmd.Flags().MarkHidden("S")
}

var wsNamePattern = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")

func usageFail(cmd *cobra.Command, step, format string, args ...any) error {
	return exitWith(cmd.ErrOrStderr(), exitcode.Usage, "%s: %s", step, fmt.Sprintf(format, args...))
}

// splitAgent reads the target of an agent command: the first operand WS.NAME, or,
// with the old -w WS, the first operand NAME. It returns the operands after it.
func splitAgent(cmd *cobra.Command, step string, lt *legacyTarget, args []string) (ws, name string, rest []string, err error) {
	if len(args) == 0 {
		return "", "", nil, usageFail(cmd, step, "WS.NAME is required")
	}
	first, rest := args[0], args[1:]
	if cmd.Flags().Changed("w") {
		printf(cmd.ErrOrStderr(), "utena: -w WS NAME is now WS.NAME\n")
		if i := strings.Index(first, "."); i >= 0 {
			if first[:i] != lt.ws {
				return "", "", nil, usageFail(cmd, step, "-w %s and %s name different workspaces", lt.ws, first)
			}
			first = first[i+1:]
		}
		return lt.ws, first, rest, nil
	}
	i := strings.Index(first, ".")
	if i < 0 {
		return "", "", nil, usageFail(cmd, step, "%q must be WS.NAME, such as ws-g.impl", first)
	}
	return first[:i], first[i+1:], rest, nil
}

// splitWorkspace reads the target of a workspace command: the first operand WS, or,
// with the old -w WS, nothing (the operands are all that follows).
func splitWorkspace(cmd *cobra.Command, step string, lt *legacyTarget, args []string) (ws string, rest []string, err error) {
	if cmd.Flags().Changed("w") {
		printf(cmd.ErrOrStderr(), "utena: -w WS is now the operand WS\n")
		return lt.ws, args, nil
	}
	if len(args) == 0 {
		return "", nil, usageFail(cmd, step, "WS is required")
	}
	return args[0], args[1:], nil
}

// serverOf returns the rex server that holds workspace ws. The utena server knows the
// host of every workspace, so the command asks it (one extra GET) instead of taking -S.
// Rex runs on this machine when the workspace is on this machine's host, when this
// machine has no host name, or when the utena server is not configured or has no row for ws.
// A leftover -S is ignored with a warning when it names the workspace's host and exits 2 otherwise.
func (l hostLookup) serverOf(cmd *cobra.Command, ws string, lt *legacyTarget) (string, error) {
	if !wsNamePattern.MatchString(ws) {
		return "", exitWith(l.stderr, exitcode.Usage, "WS %q must match %s", ws, wsNamePattern)
	}
	given := cmd.Flags().Changed("S")
	conn, err := loadUtena(l.env)
	if err != nil {
		if given {
			return "", printCoded(l.stderr, "-S", err)
		}
		return "", nil
	}
	row, err := conn.api.GetWorkspace(cmd.Context(), ws)
	switch {
	case err == nil:
	case notFound(err):
		if given {
			printf(cmd.ErrOrStderr(), "utena: -S is no longer needed: the utena server knows each workspace's host\n")
			return l.endpoint(cmd.Context(), lt.server)
		}
		return "", nil
	default:
		return "", exitWith(l.stderr, exitcode.Other, "server: look up workspace %s: %v", ws, err)
	}
	if given {
		if lt.server != row.Host {
			return "", exitWith(l.stderr, exitcode.Usage, "workspace %s is on %s", ws, row.Host)
		}
		printf(cmd.ErrOrStderr(), "utena: -S is no longer needed: the utena server knows each workspace's host\n")
	}
	return l.endpointOfHere(cmd.Context(), conn.cfg.Host, row.Host)
}

// endpointOfHere is "" (rex on this machine) when host is this machine's own host or
// this machine has no host name, and the host's endpoint otherwise.
func (l hostLookup) endpointOfHere(ctx context.Context, own, host string) (string, error) {
	if own == "" || own == host {
		return "", nil
	}
	return l.endpoint(ctx, host)
}

// hostFlag reads --host (and the old -S, with a warning) of a command that picks a host.
// It returns the host's name and its endpoint, both empty when the flag is absent.
func (l hostLookup) hostFlag(cmd *cobra.Command, host, old *string) (name, endpoint string, err error) {
	switch {
	case cmd.Flags().Changed("host") && cmd.Flags().Changed("S"):
		return "", "", exitWith(l.stderr, exitcode.Usage, "-S is now --host: give only --host")
	case cmd.Flags().Changed("S"):
		printf(cmd.ErrOrStderr(), "utena: -S is now --host\n")
		*host = *old
	case !cmd.Flags().Changed("host"):
		return "", "", nil
	}
	endpoint, err = l.endpoint(cmd.Context(), *host)
	if err != nil {
		return "", "", printCoded(l.stderr, "--host", err)
	}
	return *host, endpoint, nil
}
