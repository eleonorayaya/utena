package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func rmOn(t *testing.T, client *api.Client, runner *rex.FakeRunner, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return runWorkspaceCLIOn(ctx, client, runner, append([]string{"rm"}, args...)...)
}

func usedBy(t *testing.T, fake *testsupport.UtenaServer, client *api.Client, workspace string, repos ...string) {
	t.Helper()
	for _, name := range repos {
		fake.AddRepo(t, name, "/r/"+name)
		if _, err := client.RecordCheckout(context.Background(), workspace, name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWorkspaceRm_SuccessClearsTheWorkspacesRowsAndFreesARepoOnlyItUsed(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	usedBy(t, fake, client, "demo", "only", "shared")
	if _, err := client.RecordCheckout(context.Background(), "other", "shared"); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := rmOn(t, client, rmFake{}.runner(), "demo")

	equal(t, 0, code, stderr)
	equal(t, "demo\n", stdout)
	equal(t, []string{"other/shared"}, fake.Rows(t))
	equal(t, nil, client.RemoveRepo(context.Background(), "only"))
	if err := client.RemoveRepo(context.Background(), "shared"); err == nil || !strings.Contains(err.Error(), "used by workspaces: other") {
		t.Errorf("shared repo: %v", err)
	}
}

func TestWorkspaceRm_ClearsOnlyAfterTheHostStep(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	usedBy(t, fake, client, "demo", "api")
	var rowsAtRemove []string
	runner := rmFake{remove: func() ([]byte, error) {
		rowsAtRemove = fake.Rows(t)
		return nil, nil
	}}.runner()

	code, _, stderr := rmOn(t, client, runner, "demo")

	equal(t, 0, code, stderr)
	equal(t, []string{"demo/api"}, rowsAtRemove)
	equal(t, []string(nil), fake.Rows(t))
}

func TestWorkspaceRm_TheRowsStayAfterAPreflightRefusalOrAFailedRemove(t *testing.T) {
	t.Parallel()

	for name, rmf := range map[string]rmFake{
		"dirty, script 9":          {preflight: failWith(9, "x: has uncommitted changes")},
		"unreadable, script 10":    {preflight: failWith(10, "x: status failed")},
		"failed remove, script 11": {remove: failWith(11, "x: worktree remove failed")},
	} {
		fake, client := fakeServerClient(t)
		usedBy(t, fake, client, "demo", "api")

		code, _, _ := rmOn(t, client, rmf.runner(), "demo")

		if code == 0 {
			t.Errorf("%s: exit 0", name)
		}
		equal(t, []string{"demo/api"}, fake.Rows(t), name)
		err := client.RemoveRepo(context.Background(), "api")
		if err == nil || !strings.Contains(err.Error(), "used by workspaces: demo") {
			t.Errorf("%s: repo not refused: %v", name, err)
		}
	}
}

func TestWorkspaceRm_NotFoundExitsThreeClearsNothingAndTheRepoIsStillRefused(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	usedBy(t, fake, client, "demo", "api")

	code, stdout, stderr := rmOn(t, client, rmFake{preflight: failWith(8, "")}.runner(), "demo")

	equal(t, 3, code)
	equal(t, "", stdout)
	equal(t, "utena: preflight: workspace demo not found\n", stderr)
	equal(t, []string{"demo/api"}, fake.Rows(t))
	code, _, stderr = runRepoOn(client, "rm", "api")
	equal(t, 1, code)
	equal(t, "utena: rm: repo api is used by workspaces: demo\n", stderr)
}

func TestWorkspaceRm_AUtenaServerFailureAfterTheHostStepIsExitFourAndARerunWithTheUtenaServerDownChangesNothing(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	usedBy(t, fake, client, "demo", "api")
	runner := rmFake{remove: func() ([]byte, error) {
		fake.Close()
		return nil, nil
	}}.runner()

	code, stdout, stderr := rmOn(t, client, runner, "demo")

	equal(t, 4, code)
	equal(t, "", stdout)
	if !strings.HasPrefix(stderr, "utena: remove: workspace demo was removed, but the utena server still lists its checkouts and the workspace; run workspace rm demo again to finish: ") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, []string{"demo/api"}, fake.Rows(t))

	again := rmFake{preflight: failWith(8, "")}.runner()
	code, _, stderr = rmOn(t, client, again, "demo")
	equal(t, 4, code)
	if !strings.HasPrefix(stderr, "utena: api: ") {
		t.Errorf("stderr %q", stderr)
	}
	equal(t, [][]string(nil), again.Calls(), "the utena server is read before the host is touched")
}

func TestWorkspaceRm_NoServerSetExitsTwoWithZeroRexCalls(t *testing.T) {
	t.Parallel()
	runner := rmFake{}.runner()

	code, stdout, stderr := rmOn(t, unset(), runner, "demo")

	equal(t, 2, code)
	equal(t, "", stdout)
	equal(t, noServerMessage, stderr)
	equal(t, [][]string(nil), runner.Calls())
}

func TestWorkspaceRm_AWorkspaceWithNoRowsRemovesFine(t *testing.T) {
	t.Parallel()
	_, client := fakeServerClient(t)

	code, stdout, stderr := rmOn(t, client, rmFake{}.runner(), "demo")

	equal(t, 0, code, stderr)
	equal(t, "demo\n", stdout)
}
