package rex_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestClient_BuildsSessionCalls(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		if slices.Contains(args, "ls") {
			return []byte(`{"sessions":[{"session_id":"s1","label":"a"},{"session_id":"s2"}]}`), nil
		}
		if slices.Contains(args, "new") {
			return []byte(`{"session_id":"s3"}`), nil
		}
		return nil, nil
	}}
	client := rex.NewClient(runner)
	ctx := context.Background()
	target := rex.Target{Session: "ignored", Server: "h"}

	sessions, err := client.ListSessions(ctx, target)
	if err != nil || len(sessions) != 2 || sessions[0].Label != "a" || sessions[1].Label != "" || sessions[1].SessionID != "s2" {
		t.Fatalf("got %+v, %v", sessions, err)
	}
	id, err := client.NewSession(ctx, target, "demo", "SCRIPT", []string{"demo"})
	if err != nil || id != "s3" {
		t.Fatalf("got %q, %v", id, err)
	}
	if err := client.KillSession(ctx, target, "s3"); err != nil {
		t.Fatal(err)
	}

	want := [][]string{
		{"--autostart=false", "-S", "h", "ls", "--json"},
		{"--autostart=false", "-S", "h", "new", "demo", "--json", "--", "sh", "-c", "SCRIPT", "sh", "demo"},
		{"--autostart=false", "-S", "h", "kill", "s3"},
	}
	got := runner.Calls()
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("call %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestClient_RejectsUnreadableSessionReplies(t *testing.T) {
	t.Parallel()

	for _, reply := range []string{"", "nope", "{}", `{"sessions":null}`, `[]`} {
		client := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte(reply), nil }})
		if _, err := client.ListSessions(context.Background(), rex.Target{}); !errors.Is(err, rex.ErrReply) {
			t.Errorf("ls %q: got %v", reply, err)
		}
	}
	for _, reply := range []string{"", "nope", "{}", `{"session_id":""}`} {
		client := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte(reply), nil }})
		if _, err := client.NewSession(context.Background(), rex.Target{}, "d", "s", nil); !errors.Is(err, rex.ErrReply) {
			t.Errorf("new %q: got %v", reply, err)
		}
	}
}

func TestEarliestSession_PicksTheSmallestIDWithTheLabel(t *testing.T) {
	t.Parallel()

	sessions := []rex.Session{
		{SessionID: "session:01a2", Label: "ws"},
		{SessionID: "session:01a0", Label: "other"},
		{SessionID: "session:01a1", Label: "ws"},
		{SessionID: "session:01a3", Label: "ws"},
	}
	got, ok := rex.EarliestSession(sessions, "ws")
	if !ok || got.SessionID != "session:01a1" {
		t.Fatalf("got %+v, %v", got, ok)
	}
	if _, ok := rex.EarliestSession(sessions, "none"); ok {
		t.Fatal("found a session for a label nobody has")
	}
}
