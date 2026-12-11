package main

import (
	"context"
	"io"
	"slices"
	"time"
)

// runWithStuck runs the command like runWithEnvironment. The CLI has no --stuck flag; the tests that
// need a short stuck limit give "--stuck D" here and it sets the service's limit instead ("0" turns
// the check off).
func runWithStuck(ctx context.Context, args []string, stdout, stderr io.Writer, svc services, env environment) int {
	svc.workspace.StuckAfter = 0
	if i := slices.Index(args, "--stuck"); i >= 0 && i+1 < len(args) {
		d, err := time.ParseDuration(args[i+1])
		if err == nil {
			if d == 0 {
				d = -1
			}
			svc.workspace.StuckAfter = d
		}
		args = slices.Delete(slices.Clone(args), i, i+2)
	}
	return runWithEnvironment(ctx, args, stdout, stderr, svc, env)
}
