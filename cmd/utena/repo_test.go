package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func runRepoOn(client *api.Client, args ...string) (int, string, string) {
	return runAppOn(context.Background(), testEnv(), client, &rex.FakeRunner{}, &workspace.FakeFiles{}, append([]string{"repo"}, args...)...)
}

func fakeServerClient(t *testing.T) (*testsupport.UtenaServer, *api.Client) {
	t.Helper()
	fake := testsupport.NewUtenaServer(t)
	return fake, newTestClient(fake.URL, 10*time.Second)
}

func TestRepoAdd_PrintsNothingAndRecordsTheRepo(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)

	code, stdout, stderr := runRepoOn(client, "add", "api", "https://h/o/api.git")

	equal(t, 0, code, stderr)
	equal(t, "", stdout)
	equal(t, "", stderr)
	equal(t, []string{"api"}, fake.RepoNames(t))
}

func TestRepoAdd_DuplicateNameExitsOne(t *testing.T) {
	t.Parallel()
	_, client := fakeServerClient(t)
	runRepoOn(client, "add", "api", "/r/api")

	code, stdout, stderr := runRepoOn(client, "add", "api", "/r/other")

	equal(t, 1, code)
	equal(t, "", stdout)
	equal(t, "utena: add: repo api already exists\n", stderr)
}

func TestRepoAdd_BadNameOrURLExitsTwoWithTheServicesMessage(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)

	for _, args := range [][]string{{"..", "/r"}, {"docs", "/r"}, {"a b", "/r"}, {"good", "x"}, {"good", "https://h/a b"}} {
		code, stdout, stderr := runRepoOn(client, append([]string{"add", "--"}, args...)...)
		equal(t, 2, code, args)
		equal(t, "", stdout)
		if len(stderr) < len("utena: add: ") || stderr[:len("utena: add: ")] != "utena: add: " {
			t.Errorf("%q: stderr %q", args, stderr)
		}
	}
	equal(t, []string(nil), fake.RepoNames(t))
}

func TestRepoAdd_WrongNumberOfOperandsExitsTwo(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)

	for _, args := range [][]string{{"add"}, {"add", "a"}, {"add", "a", "/b", "c"}, {"ls", "x"}, {"rm"}, {"rm", "a", "b"}, {"add", "-x", "a", "/b"}, {"ls", "--json"}} {
		code, _, _ := runRepoOn(client, args...)
		equal(t, 2, code, args)
	}
	equal(t, []string(nil), fake.RepoNames(t))
}

func TestRepoLs_PrintsNameTabURLSortedAndNothingWhenEmpty(t *testing.T) {
	t.Parallel()
	_, client := fakeServerClient(t)

	code, stdout, stderr := runRepoOn(client, "ls")
	equal(t, 0, code, stderr)
	equal(t, "", stdout)

	runRepoOn(client, "add", "web", "git@h:o/web.git")
	runRepoOn(client, "add", "api", "https://h/o/api.git")
	runRepoOn(client, "add", "B", "/abs/B")
	code, stdout, stderr = runRepoOn(client, "ls")

	equal(t, 0, code, stderr)
	equal(t, "B\t/abs/B\napi\thttps://h/o/api.git\nweb\tgit@h:o/web.git\n", stdout)
	equal(t, "", stderr)
}

func TestRepoRm_ForgetsARepoAndAnUnknownNameExitsThree(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	runRepoOn(client, "add", "api", "/r/api")

	code, stdout, stderr := runRepoOn(client, "rm", "api")
	equal(t, 0, code, stderr)
	equal(t, "", stdout)
	equal(t, "", stderr)
	equal(t, []string(nil), fake.RepoNames(t))

	code, stdout, stderr = runRepoOn(client, "rm", "api")
	equal(t, 3, code)
	equal(t, "", stdout)
	equal(t, "utena: rm: repo api is not known\n", stderr)
}

func TestRepoRm_IsRefusedWhileWorkspacesUseItNamingThem(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	runRepoOn(client, "add", "api", "/r/api")
	for _, ws := range []string{"b", "a"} {
		_, err := client.RecordCheckout(context.Background(), ws, "api")
		if err != nil {
			t.Fatal(err)
		}
	}

	code, stdout, stderr := runRepoOn(client, "rm", "api")

	equal(t, 1, code)
	equal(t, "", stdout)
	equal(t, "utena: rm: repo api is used by workspaces: a, b\n", stderr)
	equal(t, []string{"api"}, fake.RepoNames(t))
}

func TestRepoCommands_NoServerSetExitsTwoWithoutARequest(t *testing.T) {
	t.Parallel()
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	t.Cleanup(srv.Close)

	for _, args := range [][]string{{"add", "a", "/b"}, {"ls"}, {"rm", "a"}} {
		code, stdout, stderr := runRepoOn(unset(), args...)
		equal(t, 2, code, args)
		equal(t, "", stdout)
		equal(t, noServerMessage, stderr)
	}
	equal(t, 0, requests)
}

func TestRepoCommands_AnUndecodableConfigIsExitTwoWithItsMessage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := dir + "/config.json"
	if err := writeConfigFile(path, "{nope"); err != nil {
		t.Fatal(err)
	}
	env := envWith(t, map[string]string{"UTENA_CONFIG": path})
	client := newServerClient(env)

	code, _, stderr := runRepoOn(client, "ls")

	equal(t, 2, code)
	if stderr == "" || stderr == noServerMessage {
		t.Errorf("stderr %q", stderr)
	}
}

func TestRepoCommands_ServiceDownExitsFour(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.Close()

	for _, args := range [][]string{{"add", "a", "/b"}, {"ls"}, {"rm", "a"}} {
		code, stdout, stderr := runRepoOn(client, args...)
		equal(t, 4, code, args)
		equal(t, "", stdout)
		if len(stderr) < len("utena: "+args[0]+": ") || stderr[:len("utena: "+args[0]+": ")] != "utena: "+args[0]+": " {
			t.Errorf("%q: stderr %q", args, stderr)
		}
	}
}

func TestRepoCommands_BadNameWithTheServiceDownIsExitFour(t *testing.T) {
	t.Parallel()
	fake, client := fakeServerClient(t)
	fake.Close()

	code, _, _ := runRepoOn(client, "add", "--", "../x", "/r")

	equal(t, 4, code)
}

func TestRepoCommands_AStalledServiceIsExitFourWithinTheTimeout(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	for _, args := range [][]string{{"add", "a", "/b"}, {"ls"}, {"rm", "a"}} {
		type result struct {
			code   int
			stderr string
		}
		done := make(chan result, 1)
		go func() {
			code, _, stderr := runRepoOn(newTestClient(srv.URL, 300*time.Millisecond), args...)
			done <- result{code, stderr}
		}()
		select {
		case res := <-done:
			equal(t, 4, res.code, args)
			if res.stderr == "" {
				t.Errorf("%q: no message", args)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%q did not return within the timeout plus a margin", args)
		}
	}
}

func TestRepo_GroupWithNoSubcommandExitsTwoAndAppearsInHelp(t *testing.T) {
	t.Parallel()
	code, _, stderr := runRepoOn(unset())
	equal(t, 2, code)
	if stderr == "" {
		t.Error("no help on stderr")
	}

	code, stdout, _ := runApp(context.Background(), testEnv(), &rex.FakeRunner{}, &workspace.FakeFiles{}, "--help")
	equal(t, 0, code)
	if !strings.Contains(stdout, "repo") {
		t.Errorf("help lacks repo: %s", stdout)
	}
}
