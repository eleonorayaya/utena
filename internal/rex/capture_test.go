package rex_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestClient_BuildsListingCalls(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		switch {
		case slices.Contains(args, "new"):
			return []byte(`{"session_id":"s9"}`), nil
		case slices.Contains(args, "run"):
			return []byte(`{"block_ids":["b1"]}`), nil
		case slices.Contains(args, "capture"):
			return []byte("out\n"), nil
		}
		return nil, nil
	}}
	client := rex.NewClient(runner)
	ctx := context.Background()

	id, err := client.NewPlainSession(ctx, rex.Target{Server: "h", Session: "ignored"}, "L")
	if err != nil {
		t.Fatal(err)
	}
	if id != "s9" {
		t.Fatalf("id %q", id)
	}
	target := rex.Target{Server: "h", Session: id}
	block, err := client.RunKeepOpen(ctx, target, "SCRIPT", nil)
	if err != nil {
		t.Fatal(err)
	}
	if block != "b1" {
		t.Fatalf("block %q", block)
	}
	if err := client.Wait(ctx, target, block); err != nil {
		t.Fatal(err)
	}
	out, err := client.Capture(ctx, target, block)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.CaptureVT(ctx, target, block); err != nil {
		t.Fatal(err)
	}
	if out != "out\n" {
		t.Fatalf("out %q", out)
	}

	want := [][]string{
		{"--autostart=false", "-S", "h", "new", "L", "--json"},
		{"--autostart=false", "-S", "h", "run", "-s", "s9", "--focus=false", "--keep-open", "--shell=none", "--json", "--", "sh", "-c", "SCRIPT", "sh"},
		{"--autostart=false", "-S", "h", "wait", "-s", "s9", "b1"},
		{"--autostart=false", "-S", "h", "capture", "-s", "s9", "-b", "b1", "--trim", "--unwrap"},
		{"--autostart=false", "-S", "h", "capture", "-s", "s9", "-b", "b1", "--trim", "--format=vt"},
	}
	if got := runner.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClient_RejectsUnreadableListingReplies(t *testing.T) {
	t.Parallel()

	for _, reply := range []string{"", "nope", "{}", `{"block_ids":[]}`, `{"block_ids":["a","b"]}`, `{"block_ids":[""]}`} {
		client := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte(reply), nil }})
		_, err := client.RunKeepOpen(context.Background(), rex.Target{}, "s", nil)
		if !errors.Is(err, rex.ErrReply) {
			t.Errorf("run %q: %v", reply, err)
		}
	}
	for _, reply := range []string{"", "nope", "{}", `{"session_id":""}`} {
		client := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte(reply), nil }})
		_, err := client.NewPlainSession(context.Background(), rex.Target{}, "L")
		if !errors.Is(err, rex.ErrReply) {
			t.Errorf("new %q: %v", reply, err)
		}
	}
}
