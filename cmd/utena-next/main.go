package main

import (
	"context"
	"io"
	"os"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
	"github.com/eleonorayaya/utena/internal/status"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const rootUsage = usage + "\n" + statusUsage + "\n" + workspaceUsage

func main() {
	client := rex.NewClient(rex.NewExec("rex"))
	services := services{send: send.NewService(client), status: status.NewService(client), workspace: workspace.NewService(client)}
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, services))
}

type services struct {
	send      *send.Service
	status    *status.Service
	workspace *workspace.Service
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, s services) int {
	if len(args) > 0 {
		switch args[0] {
		case "send":
			return runSend(ctx, args[1:], stdout, stderr, s.send)
		case "workspace":
			return runWorkspace(ctx, args[1:], stdout, stderr, s.workspace)
		case "status":
			return runStatus(ctx, args[1:], stdout, stderr, s.status)
		}
	}
	printf(stderr, "%s\n", rootUsage)
	return send.ExitUsage
}
