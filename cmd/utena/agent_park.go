package main

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/exitcode"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const exitAlreadySatisfied = 10

func newAgentPark(service *workspace.Service, client *api.Client, lookup hostLookup) *cobra.Command {
	var ws, server, then string
	cmd := &cobra.Command{
		Use:   "park -w WS [-S HOST] NAME --then PROMPT -- WATCH_ARGS...",
		Short: "End an agent's process until work watch matches, then resume it with PROMPT",
		Args: func(cmd *cobra.Command, args []string) error {
			if positionalCount(cmd, args) != 1 || cmd.ArgsLenAtDash() < 0 || len(args) < 2 {
				return errors.New("NAME and -- followed by the arguments of work watch are required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			const step = "park"
			name, watch := args[0], args[1:]
			if err := api.ValidateText("--then", then); err != nil {
				return workUsage(cmd, step, "%v", err)
			}
			for _, arg := range watch {
				if strings.ContainsAny(arg, "\r\n") {
					return workUsage(cmd, step, "the watch arguments must be single lines")
				}
			}
			for _, part := range []struct{ what, value string }{{"-w", ws}, {"NAME", name}} {
				if !api.CallerPattern().MatchString(part.value) {
					return workUsage(cmd, step, "%s %q must match %s", part.what, part.value, api.CallerPattern())
				}
			}
			if err := lookup.resolve(cmd.Context(), cmd, "S", &server); err != nil {
				return err
			}
			if err := repoConfigured(cmd, client); err != nil {
				return err
			}
			w, err := parseWatch(cmd, watch)
			if err != nil {
				return err
			}
			if satisfied, err := w.poll(cmd, identity{client: client.As(ws, name), ws: ws, agent: name}); err != nil {
				return err
			} else if satisfied {
				return &exitCodeError{code: exitAlreadySatisfied}
			}
			parked, err := service.ParkAgent(cmd.Context(), server, ws, name, watch, then)
			return finish(cmd, parked, err)
		},
	}
	cmd.Flags().StringVarP(&ws, "w", "w", "", "workspace (required)")
	cmd.Flags().StringVarP(&server, "S", "S", "", "rex server")
	cmd.Flags().StringVar(&then, "then", "", "the prompt the agent gets when it resumes (required)")
	return cmd
}

func parseWatch(cmd *cobra.Command, args []string) (*workWatch, error) {
	probe := &cobra.Command{Use: "watch"}
	probe.SetErr(cmd.ErrOrStderr())
	var fl watchFlags
	fl.addFlags(probe)
	if err := probe.ParseFlags(args); err != nil {
		printf(cmd.ErrOrStderr(), "utena: work watch: %v\n", err)
		return nil, &exitCodeError{code: exitcode.Usage}
	}
	if probe.Flags().NArg() > 0 {
		return nil, workUsage(cmd, "watch", "unexpected argument %q", probe.Flags().Arg(0))
	}
	if err := fl.validate(probe, "watch"); err != nil {
		return nil, err
	}
	fl.once = true
	return &workWatch{watchFlags: fl}, nil
}
