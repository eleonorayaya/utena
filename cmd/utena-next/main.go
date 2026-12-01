package main

import (
	"context"
	"os"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
)

func main() {
	client := rex.NewClient(rex.NewExec("rex"))
	service := send.NewService(client)
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, service))
}
