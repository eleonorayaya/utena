package main

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
	"github.com/eleonorayaya/utena/internal/status"
)

const statusUsage = "usage: utena-next status [-s SESSION] [-S SERVER]"

func runStatus(ctx context.Context, args []string, stdout, stderr io.Writer, service *status.Service) int {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printf(stderr, "%s\n", statusUsage) }
	session := flags.String("s", "", "rex session")
	server := flags.String("S", "", "rex server")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return send.ExitDone
		}
		return send.ExitUsage
	}
	if flags.NArg() != 0 {
		printf(stderr, "utena-next: status takes no arguments\n%s\n", statusUsage)
		return send.ExitUsage
	}

	lines, err := service.Run(ctx, rex.Target{Session: *session, Server: *server})
	if err != nil {
		var exitErr *rex.ExitError
		if errors.As(err, &exitErr) {
			printf(stderr, "%s", exitErr.Stderr)
			return exitErr.ExitCode()
		}
		printf(stderr, "%v\n", err)
		return send.ExitRex
	}

	for _, line := range lines {
		printf(stdout, "%s\n", line)
	}
	return send.ExitDone
}
