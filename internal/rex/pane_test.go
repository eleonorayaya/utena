package rex_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestClient_RunPaneBuildsTheCallAndReadsTheBlockID(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return rex.Fixture(t, "run-reply"), nil }}
	target := rex.Target{Session: "work", Server: "h"}

	id, err := rex.NewClient(runner).RunPane(context.Background(), target, "agent1", "SCRIPT", []string{"ws", "-x p"})
	if err != nil || id != "block:01a23555-6bb0-78be-8d0d-e7de3ea4d6f1" {
		t.Fatalf("got %q, %v", id, err)
	}
	want := []string{"--autostart=false", "-S", "h", "run", "-s", "work", "--label", "agent1", "--focus=false", "--json", "--", "sh", "-c", "SCRIPT", "sh", "ws", "-x p"}
	if got := runner.Calls()[0]; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClient_RunPaneWindowReturnsTheWindowID(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return rex.Fixture(t, "run-reply"), nil }}
	block, window, err := rex.NewClient(runner).RunPaneWindow(context.Background(), rex.Target{}, "a", "S", nil)
	if err != nil || block != "block:01a23555-6bb0-78be-8d0d-e7de3ea4d6f1" || window != "window:01a23555-6bc0-739d-9ec7-2fab05fe1ba7" {
		t.Fatalf("got %q, %q, %v", block, window, err)
	}
}

func TestClient_RenameWindowBuildsTheCall(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, nil }}
	target := rex.Target{Session: "work", Server: "h"}
	if err := rex.NewClient(runner).RenameWindow(context.Background(), target, "window:w", "agent1"); err != nil {
		t.Fatal(err)
	}
	want := []string{"--autostart=false", "-S", "h", "window", "rename", "-s", "work", "window:w", "agent1"}
	if got := runner.Calls()[0]; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClient_RunPaneRejectsUnreadableReplies(t *testing.T) {
	t.Parallel()

	for _, reply := range []string{"", "nope", "{}", `{"block_ids":[]}`, `{"block_ids":[""]}`, `{"block_ids":["a","b"]}`} {
		client := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte(reply), nil }})
		if _, err := client.RunPane(context.Background(), rex.Target{}, "l", "s", nil); !errors.Is(err, rex.ErrReply) {
			t.Errorf("reply %q: got %v", reply, err)
		}
	}
}

func TestClient_PaneCallsPassRunnerErrorsThrough(t *testing.T) {
	t.Parallel()

	want := &rex.ExitError{Status: 3, Stderr: "no such block\n"}
	client := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, want }})
	if _, err := client.RunPane(context.Background(), rex.Target{}, "l", "s", nil); err != want {
		t.Errorf("run: %v", err)
	}
}

func TestAppStatusFixtures_ReadAsEventsAndAsStatus(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, state, kind, msg string }{
		{"idle", "idle", "", ""},
		{"working", "working", "", ""},
		{"blocked", "blocked", "permission", "Permission required"},
		{"done", "done", "", ""},
		{"error", "error", "", ""},
	}
	for _, tt := range tests {
		event, err := rex.ParseEvent(rex.Fixture(t, "e-app-"+tt.name))
		if err != nil {
			t.Fatal(err)
		}
		if event.Kind != rex.KindStatusChanged || event.StatusID != "" || event.State != tt.state || event.StatusKind != tt.kind || event.Msg != tt.msg {
			t.Errorf("%s event: got %+v", tt.name, event)
		}
		runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return rex.Fixture(t, "status-app-"+tt.name), nil }}
		records, err := rex.NewClient(runner).ProgramStatus(context.Background(), rex.Target{}, "block:1")
		if err != nil {
			t.Fatal(err)
		}
		root, ok := rex.Root(records)
		if !ok || root.State != tt.state || root.Kind != tt.kind || root.Msg != tt.msg {
			t.Errorf("%s status: got %+v", tt.name, records)
		}
	}
}

func TestTrustPromptFixtures_ReadAsAPermissionBlock(t *testing.T) {
	t.Parallel()

	event, err := rex.ParseEvent(rex.Fixture(t, "e-trust-prompt"))
	if err != nil {
		t.Fatal(err)
	}
	if event.Kind != rex.KindStatusChanged || event.StatusID != "" || event.State != "blocked" || event.StatusKind != "permission" || event.Msg != "trust this folder" {
		t.Fatalf("got %+v", event)
	}

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return rex.Fixture(t, "status-trust"), nil }}
	records, err := rex.NewClient(runner).ProgramStatus(context.Background(), rex.Target{}, "block:1")
	if err != nil {
		t.Fatal(err)
	}
	root, ok := rex.Root(records)
	if !ok || root.State != "blocked" || root.Kind != "permission" || root.Msg != "trust this folder" {
		t.Fatalf("got %+v", records)
	}
}

func TestClient_CloseBlockBuildsTheCallAndPassesErrorsThrough(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	target := rex.Target{Session: "work", Server: "h"}
	if err := rex.NewClient(runner).CloseBlock(context.Background(), target, "block:b1"); err != nil {
		t.Fatal(err)
	}
	want := []string{"--autostart=false", "-S", "h", "block", "close", "-s", "work", "block:b1"}
	if got := runner.Calls()[0]; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	exit := &rex.ExitError{Status: 3, Stderr: "not found\n"}
	client := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, exit }})
	if err := client.CloseBlock(context.Background(), target, "block:b1"); err != exit {
		t.Errorf("got %v", err)
	}
}
