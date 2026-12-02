package main

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const workspaceUsage = "usage: utena-next workspace new [-s SESSION] [-S HOST] NAME"

func runWorkspace(ctx context.Context, args []string, stdout, stderr io.Writer, service *workspace.Service) int {
	if len(args) == 0 || args[0] != "new" {
		printf(stderr, "%s\n", workspaceUsage)
		return workspace.ExitUsage
	}
	flags := flag.NewFlagSet("workspace new", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printf(stderr, "%s\n", workspaceUsage) }
	session := flags.String("s", "", "rex session")
	server := flags.String("S", "", "rex server")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return workspace.ExitDone
		}
		return workspace.ExitUsage
	}
	if flags.NArg() != 1 {
		printf(stderr, "utena-next: exactly one NAME is required\n%s\n", workspaceUsage)
		return workspace.ExitUsage
	}

	path, err := service.New(ctx, rex.Target{Session: *session, Server: *server}, flags.Arg(0))
	if err != nil {
		printf(stderr, "utena-next: %v\n", err)
		var wsErr *workspace.Error
		if errors.As(err, &wsErr) {
			return wsErr.Code
		}
		return workspace.ExitRex
	}
	printf(stdout, "%s\n", path)
	return workspace.ExitDone
}
