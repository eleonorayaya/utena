package rex_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func inspectJSON(blockID string) []byte {
	return []byte(`{"session_id":"session:01a23053-ff40-736b-b512-be5f63c36586","block":{"block_id":"` + blockID + `","label":"agent"}}`)
}

func TestClient_BuildsEveryCall(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{
		OnRun: func(args []string) ([]byte, error) {
			return inspectJSON("block:b"), nil
		},
		Proc: rex.NewFakeProcess(1),
	}
	client := rex.NewClient(runner)
	ctx := context.Background()
	target := rex.Target{Session: "work", Server: "host1"}

	block, err := client.InspectBlock(ctx, target, "agent")
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if block.BlockID != "block:b" || block.SessionID != "session:01a23053-ff40-736b-b512-be5f63c36586" {
		t.Fatalf("got %+v", block)
	}
	if err := client.Send(ctx, target, "agent", "-foo"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := client.SendKey(ctx, target, "agent", "enter"); err != nil {
		t.Fatalf("send-key: %v", err)
	}
	if _, err := client.Subscribe(ctx, rex.Target{Session: "session:x", Server: "host1"}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	want := [][]string{
		{"--autostart=false", "-S", "host1", "block", "inspect", "-s", "work", "--json", "--", "agent"},
		{"--autostart=false", "-S", "host1", "send", "-s", "work", "-b", "agent", "--", "-foo"},
		{"--autostart=false", "-S", "host1", "send-key", "-s", "work", "-b", "agent", "enter"},
		{"--autostart=false", "-S", "host1", "events", "-s", "session:x", "--json"},
	}
	got := runner.Calls()
	if len(got) != len(want) {
		t.Fatalf("got %d calls: %v", len(got), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("call %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestClient_BuildsCopyCalls(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	client := rex.NewClient(runner)
	ctx := context.Background()

	if err := client.Copy(ctx, "host1", []string{":a/b", ":c"}, "/stage/"); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if err := client.Copy(ctx, "", []string{"/stage/x"}, ":d"); err != nil {
		t.Fatalf("copy: %v", err)
	}

	want := [][]string{
		{"--autostart=false", "-S", "host1", "cp", "-r", "--", ":a/b", ":c", "/stage/"},
		{"--autostart=false", "cp", "-r", "--", "/stage/x", ":d"},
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

func TestClient_OmitsUnsetScope(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{}
	client := rex.NewClient(runner)

	if err := client.Send(context.Background(), rex.Target{}, "agent", "hi"); err != nil {
		t.Fatalf("send: %v", err)
	}

	want := []string{"--autostart=false", "send", "-b", "agent", "--", "hi"}
	if got := runner.Calls()[0]; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClient_InspectRejectsUnreadableOutput(t *testing.T) {
	t.Parallel()

	for _, out := range []string{"not json", `{}`, `{"session_id":"s"}`} {
		runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte(out), nil }}
		_, err := rex.NewClient(runner).InspectBlock(context.Background(), rex.Target{}, "agent")
		if err == nil {
			t.Fatalf("want an error for %q", out)
		}
	}
}

func TestClient_PassesRunnerErrorsThrough(t *testing.T) {
	t.Parallel()

	want := &rex.ExitError{Status: 3, Stderr: "block target \"x\" not found\n"}
	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return nil, want }}

	err := rex.NewClient(runner).Send(context.Background(), rex.Target{}, "x", "hi")

	var got *rex.ExitError
	if !errors.As(err, &got) || got != want {
		t.Fatalf("got %v", err)
	}
	if got.Error() != "block target \"x\" not found" {
		t.Fatalf("message: %q", got.Error())
	}
}

func TestClient_BuildsStatusCalls(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{
		OnRun: func(args []string) ([]byte, error) {
			if slices.Contains(args, "ls") {
				return rex.Fixture(t, "status-e1-block-ls"), nil
			}
			return rex.Fixture(t, "status-e2-blocked"), nil
		},
	}
	client := rex.NewClient(runner)
	ctx := context.Background()
	target := rex.Target{Session: "work", Server: "host1"}

	blocks, err := client.ListBlocks(ctx, target)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(blocks) != 3 || blocks[1] != (rex.BlockInfo{BlockID: "block:01a230f5-bb4d-7afc-b3ff-f80b317a3bc6", Label: "agent-a", Flavor: rex.TerminalFlavor}) {
		t.Fatalf("got %+v", blocks)
	}
	records, err := client.ProgramStatus(ctx, target, blocks[1].BlockID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if len(records) != 2 || records[0].State != "blocked" || records[1].ID == "" {
		t.Fatalf("got %+v", records)
	}

	want := [][]string{
		{"--autostart=false", "-S", "host1", "block", "ls", "-s", "work", "--json"},
		{"--autostart=false", "-S", "host1", "block", "call", "-s", "work", "-b", "block:01a230f5-bb4d-7afc-b3ff-f80b317a3bc6", "program_status"},
	}
	got := runner.Calls()
	if len(got) != len(want) {
		t.Fatalf("got %d calls: %v", len(got), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("call %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestClient_StatusRejectsUnreadableOutput(t *testing.T) {
	t.Parallel()

	runner := &rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return []byte("not json"), nil }}
	client := rex.NewClient(runner)
	if _, err := client.ListBlocks(context.Background(), rex.Target{}); err == nil {
		t.Fatal("want an error from ListBlocks")
	}
	if _, err := client.ProgramStatus(context.Background(), rex.Target{}, "block:1"); err == nil {
		t.Fatal("want an error from ProgramStatus")
	}
}

func TestRoot_IsTheFirstRecordWithoutAnID(t *testing.T) {
	t.Parallel()

	records := []rex.Record{{ID: "child", State: "working"}, {State: "blocked"}, {State: "done"}}
	root, ok := rex.Root(records)
	if !ok || root.State != "blocked" {
		t.Fatalf("got %+v, %v", root, ok)
	}
	if _, ok := rex.Root(records[:1]); ok {
		t.Fatal("a child is not a root")
	}
	if !rex.IsRoot("") || rex.IsRoot("x") {
		t.Fatal("IsRoot")
	}
}

func TestExitError_MapsCodes(t *testing.T) {
	t.Parallel()

	tests := map[int]int{1: 4, 2: 2, 3: 3, 4: 4, 5: 4, 6: 4, 7: 4, 130: 4, -1: 4}
	for status, want := range tests {
		if got := (&rex.ExitError{Status: status}).ExitCode(); got != want {
			t.Errorf("status %d: got %d, want %d", status, got, want)
		}
	}
}

func TestWorkRunning_IsTrueOnlyForANonRootRecordThatIsWorking(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"status-bg-shell-turn-ended", "status-bg-shell-and-tool", "status-bg-shell-root-done"} {
		records, err := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return rex.Fixture(t, name), nil }}).ProgramStatus(context.Background(), rex.Target{}, "block:1")
		if err != nil {
			t.Fatal(err)
		}
		if !rex.WorkRunning(records) {
			t.Errorf("%s: want work running, got %+v", name, records)
		}
	}
	for _, name := range []string{"status-done", "status-e3-empty"} {
		records, err := rex.NewClient(&rex.FakeRunner{OnRun: func([]string) ([]byte, error) { return rex.Fixture(t, name), nil }}).ProgramStatus(context.Background(), rex.Target{}, "block:1")
		if err != nil {
			t.Fatal(err)
		}
		if rex.WorkRunning(records) {
			t.Errorf("%s: want no work, got %+v", name, records)
		}
	}
	if rex.WorkRunning([]rex.Record{{State: "working"}}) {
		t.Error("a working root is not work running")
	}
	// The end of a shell's record is not recorded anywhere; this invented record only pins the rule.
	if rex.WorkRunning([]rex.Record{{State: "working"}, {ID: "bgshell01", State: "done"}}) {
		t.Error("a non-root record that is done is not work running")
	}
}
