package main

import (
	"bytes"
	"context"
	"os"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func unset() *api.Client { return api.NewUnsetClient(api.ErrNoServer) }

func newTestClient(url string, timeout time.Duration) *api.Client {
	return api.NewClient(url, testsupport.HTTPClient(url), timeout, timeout)
}

func writeConfigFile(path, content string) error { return os.WriteFile(path, []byte(content), 0o600) }

func testServicesOn(runner *rex.FakeRunner, files workspace.Files, client *api.Client) services {
	rc := rex.NewClient(runner)
	return services{workspace: workspace.NewService(rc, files, workspace.FixedSuffix("t0"), time.Second, client, testLocal()), rex: rc, utena: client}
}

func runAppOn(ctx context.Context, env environment, client *api.Client, runner *rex.FakeRunner, files workspace.Files, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runWithEnvironment(ctx, args, &stdout, &stderr, testServicesOn(runner, files, client), env)
	return code, stdout.String(), stderr.String()
}
