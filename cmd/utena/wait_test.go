package main

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func waitClient(records []rex.Record, events ...rex.Event) *rex.FakeClient {
	return &rex.FakeClient{
		PaneResult: testPane,
		Records:    map[string][]rex.Record{testPane.BlockID: records},
		Events:     events,
	}
}

func TestWait_ReturnsAtOnceWhenAlreadyStopped(t *testing.T) {
	t.Parallel()
	blocked := rex.Record{State: "blocked", Kind: "permission", Msg: "Allow edit?", UpdatedAt: at(1)}
	tests := []struct {
		name    string
		records []rex.Record
		args    []string
		want    string
	}{
		{"idle", []rex.Record{record("idle", 1)}, nil, "idle\n"},
		{"done", []rex.Record{record("done", 1)}, nil, "done\n"},
		{"error", []rex.Record{record("error", 1)}, nil, "error\n"},
		{"blocked", []rex.Record{blocked}, nil, "blocked permission: Allow edit?\n"},
		{"blocked as json", []rex.Record{blocked}, []string{"--json"}, `{"activity":"blocked","kind":"permission","msg":"Allow edit?"}` + "\n"},
		{"idle as json", []rex.Record{{State: "idle", Msg: "ready", UpdatedAt: at(1)}}, []string{"--json"}, `{"activity":"idle"}` + "\n"},
		{"no record", nil, nil, "unknown\n"},
		{"only a child record working", []rex.Record{{ID: "build", State: "working", UpdatedAt: at(1)}}, nil, "unknown\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := waitClient(tt.records)
			code, out, _ := runApp(client, "", append([]string{"wait", "-b", "agent"}, tt.args...)...)
			if code != exitOK || out != tt.want {
				t.Errorf("got exit %d and %q, want exit 0 and %q", code, out, tt.want)
			}
			assertCalls(t, client, "pane agent", "watch session:work", "program_status block:agent")
		})
	}
}

func TestWait_ReturnsOnFirstChangeThatIsNotWorking(t *testing.T) {
	t.Parallel()
	client := waitClient([]rex.Record{record("working", 1)},
		changed("block:other", record("idle", 2)),
		closed("block:other"),
		removed("block:other", "prompt", ""),
		changed(testPane.BlockID, rex.Record{ID: "build", State: "idle", UpdatedAt: at(2)}),
		changed(testPane.BlockID, record("working", 3)),
		changed(testPane.BlockID, rex.Record{State: "blocked", Kind: "question", Msg: "Which branch?", UpdatedAt: at(4)}),
		changed(testPane.BlockID, record("idle", 5)),
	)
	code, out, _ := runApp(client, "", "wait")
	if code != exitOK || out != "blocked question: Which branch?\n" {
		t.Errorf("got exit %d and %q", code, out)
	}
}

func TestWait_IgnoresEventsFromBeforeTheStatusRead(t *testing.T) {
	t.Parallel()
	client := waitClient([]rex.Record{record("working", 5)},
		changed(testPane.BlockID, record("done", 3)),
		changed(testPane.BlockID, record("working", 5)),
		changed(testPane.BlockID, record("idle", 6)),
	)
	code, out, _ := runApp(client, "", "wait")
	if code != exitOK || out != "idle\n" {
		t.Errorf("got exit %d and %q, want idle", code, out)
	}
}

func TestWait_ChecksARemovalFromBeforeCatchingUp(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		later []rex.Record
		want  string
		calls int
	}{
		{"stale removal", []rex.Record{record("working", 5)}, "idle\n", 2},
		{"fresh removal", []rex.Record{}, "unknown\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := waitClient([]rex.Record{record("working", 5)},
				removed(testPane.BlockID, "prompt", ""),
				changed(testPane.BlockID, record("working", 5)),
				changed(testPane.BlockID, record("idle", 6)),
			)
			client.LaterRecords = map[string][]rex.Record{testPane.BlockID: tt.later}
			code, out, _ := runApp(client, "", "wait")
			if code != exitOK || out != tt.want {
				t.Errorf("got exit %d and %q, want %q", code, out, tt.want)
			}
			assertCalls(t, client, "pane ", "watch session:work", "program_status block:agent", "program_status block:agent")
		})
	}
}

func TestWait_RemovalAfterCatchingUpMeansUnknown(t *testing.T) {
	t.Parallel()
	client := waitClient([]rex.Record{record("working", 5)},
		changed(testPane.BlockID, record("working", 6)),
		removed(testPane.BlockID, "foreground", "", "sub"),
	)
	code, out, _ := runApp(client, "", "wait")
	if code != exitOK || out != "unknown\n" {
		t.Errorf("got exit %d and %q, want unknown", code, out)
	}
}

func TestWait_ForGivesExit5(t *testing.T) {
	t.Parallel()
	client := waitClient([]rex.Record{record("working", 1)}, changed("block:other", record("idle", 2)))
	code, out, errOut := runApp(client, "", "wait", "--for", "20ms")
	if code != exitTimedOut || out != "" {
		t.Errorf("got exit %d and %q, want exit %d and nothing", code, out, exitTimedOut)
	}
	if errOut != "Error: timed out\n" {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestWait_PaneGoingAwayGivesExit3(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		event rex.Event
	}{
		{"pane closed", closed(testPane.BlockID)},
		{"agent exited", removed(testPane.BlockID, "child_exited", "")},
		{"session destroyed", rex.Event{Type: rex.SessionDestroyed, SessionID: testPane.SessionID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := waitClient([]rex.Record{record("working", 1)}, tt.event)
			code, out, errOut := runApp(client, "", "wait")
			if code != exitNotFound || out != "exited\n" {
				t.Errorf("got exit %d and %q, want exit %d and exited", code, out, exitNotFound)
			}
			if errOut != "Error: the pane went away\n" {
				t.Errorf("stderr = %q", errOut)
			}
		})
	}
}

func TestWait_PassesThroughRexExitCodes(t *testing.T) {
	t.Parallel()
	notFound := &rex.ExitError{Code: 3, Stderr: "block target \"x\" not found"}
	unreachable := &rex.ExitError{Code: 4, Stderr: "no Rex server is running"}
	usage := &rex.ExitError{Code: 2, Stderr: "bad flag"}
	tests := []struct {
		name   string
		setup  func(*rex.FakeClient)
		want   int
		stderr string
	}{
		{"pane not found", func(c *rex.FakeClient) { c.PaneErr = notFound }, 3, "Error: block target \"x\" not found\n"},
		{"pane unreachable", func(c *rex.FakeClient) { c.PaneErr = unreachable }, 4, "Error: no Rex server is running\n"},
		{"watch unreachable", func(c *rex.FakeClient) { c.WatchErr = unreachable }, 4, "Error: no Rex server is running\n"},
		{"status not found", func(c *rex.FakeClient) { c.StatusErr = map[string]error{testPane.BlockID: notFound} }, 3, "Error: block target \"x\" not found\n"},
		{"stream lost the server", func(c *rex.FakeClient) {
			c.Events = []rex.Event{{Type: rex.StreamEnded, Err: unreachable}}
		}, 4, "Error: no Rex server is running\n"},
		{"invalid rex command line", func(c *rex.FakeClient) { c.PaneErr = usage }, 2, "Error: bad flag\n"},
		{"other rex failure", func(c *rex.FakeClient) { c.PaneErr = &rex.ExitError{Code: 1, Stderr: "boom"} }, 1, "Error: boom\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := waitClient([]rex.Record{record("working", 1)})
			tt.setup(client)
			code, out, errOut := runApp(client, "", "wait")
			if code != tt.want || out != "" || errOut != tt.stderr {
				t.Errorf("got exit %d, stdout %q, stderr %q; want exit %d, stderr %q", code, out, errOut, tt.want, tt.stderr)
			}
		})
	}
}
