package main

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const (
	workspaceNewUsage      = "usage: utena-next workspace new [-s SESSION] [-S HOST] NAME"
	workspaceCheckoutUsage = "usage: utena-next workspace checkout -w WS [-s SESSION] [-S HOST] [--branch B] [--base B] REPO"
	workspaceStartUsage    = "usage: utena-next workspace start [-S HOST] WS"
	workspaceUsage         = workspaceNewUsage + "\n" + workspaceCheckoutUsage + "\n" + workspaceStartUsage
)

func runWorkspace(ctx context.Context, args []string, stdout, stderr io.Writer, service *workspace.Service) int {
	if len(args) > 0 && args[0] == "checkout" {
		return runCheckout(ctx, args[1:], stdout, stderr, service)
	}
	if len(args) > 0 && args[0] == "start" {
		return runStart(ctx, args[1:], stdout, stderr, service)
	}
	if len(args) == 0 || args[0] != "new" {
		printf(stderr, "%s\n", workspaceUsage)
		return workspace.ExitUsage
	}
	flags := flag.NewFlagSet("workspace new", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printf(stderr, "%s\n", workspaceNewUsage) }
	session := flags.String("s", "", "rex session")
	server := flags.String("S", "", "rex server")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return workspace.ExitDone
		}
		return workspace.ExitUsage
	}
	if flags.NArg() != 1 {
		printf(stderr, "utena-next: exactly one NAME is required\n%s\n", workspaceNewUsage)
		return workspace.ExitUsage
	}

	path, err := service.New(ctx, rex.Target{Session: *session, Server: *server}, flags.Arg(0))
	return finish(stdout, stderr, path, err)
}

func runCheckout(ctx context.Context, args []string, stdout, stderr io.Writer, service *workspace.Service) int {
	flags := flag.NewFlagSet("workspace checkout", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printf(stderr, "%s\n", workspaceCheckoutUsage) }
	ws := flags.String("w", "", "workspace")
	session := flags.String("s", "", "rex session")
	server := flags.String("S", "", "rex server")
	branch := flags.String("branch", "", "new branch, default the workspace name")
	base := flags.String("base", "", "base branch, default the repo's default branch")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return workspace.ExitDone
		}
		return workspace.ExitUsage
	}
	if flags.NArg() != 1 {
		printf(stderr, "utena-next: exactly one REPO is required\n%s\n", workspaceCheckoutUsage)
		return workspace.ExitUsage
	}
	opts := workspace.CheckoutOptions{Workspace: *ws, Repo: flags.Arg(0)}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "branch":
			opts.Branch = branch
		case "base":
			opts.Base = base
		}
	})

	path, err := service.Checkout(ctx, rex.Target{Session: *session, Server: *server}, opts)
	return finish(stdout, stderr, path, err)
}

func runStart(ctx context.Context, args []string, stdout, stderr io.Writer, service *workspace.Service) int {
	flags := flag.NewFlagSet("workspace start", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printf(stderr, "%s\n", workspaceStartUsage) }
	server := flags.String("S", "", "rex server")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return workspace.ExitDone
		}
		return workspace.ExitUsage
	}
	if flags.NArg() != 1 {
		printf(stderr, "utena-next: exactly one WS is required\n%s\n", workspaceStartUsage)
		return workspace.ExitUsage
	}

	name, err := service.Start(ctx, rex.Target{Server: *server}, flags.Arg(0))
	return finish(stdout, stderr, name, err)
}

func finish(stdout, stderr io.Writer, path string, err error) int {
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
