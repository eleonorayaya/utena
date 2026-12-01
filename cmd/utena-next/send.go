package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
)

const usage = "usage: utena-next send -b PANE [-s SESSION] [-S SERVER] [--for DURATION] TEXT"

func run(ctx context.Context, args []string, stdout, stderr io.Writer, service *send.Service) int {
	if len(args) == 0 || args[0] != "send" {
		printf(stderr, "%s\n", usage)
		return send.ExitUsage
	}

	flags := flag.NewFlagSet("send", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printf(stderr, "%s\n", usage) }
	pane := flags.String("b", "", "pane, as a rex block label or ID")
	session := flags.String("s", "", "rex session")
	server := flags.String("S", "", "rex server")
	wait := flags.Duration("for", 0, "stop waiting after this long")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return send.ExitDone
		}
		return send.ExitUsage
	}

	if *pane == "" {
		return usageError(stderr, "-b is required")
	}
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		return usageError(stderr, "exactly one non-empty TEXT is required")
	}
	if *wait < 0 {
		return usageError(stderr, "--for must not be negative")
	}

	result, err := service.Run(ctx, send.Request{
		Target: rex.Target{Session: *session, Server: *server},
		Pane:   *pane,
		Text:   flags.Arg(0),
		For:    *wait,
	})
	if err != nil {
		printf(stderr, "utena-next: %v\n", err)
		var sendErr *send.Error
		if errors.As(err, &sendErr) {
			return sendErr.Code
		}
		return send.ExitRex
	}

	printResult(stdout, result)
	return result.ExitCode()
}

func printf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func usageError(stderr io.Writer, msg string) int {
	printf(stderr, "utena-next: %s\n%s\n", msg, usage)
	return send.ExitUsage
}

func printResult(stdout io.Writer, result send.Result) {
	printf(stdout, "%s\n", result.State)
	if result.Kind != "" {
		printf(stdout, "kind: %s\n", result.Kind)
	}
	if result.Msg != "" {
		printf(stdout, "msg: %s\n", result.Msg)
	}
}
