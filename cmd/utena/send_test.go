package main

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func TestSend_TypesTextThenPressesEnter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		stdin string
		args  []string
		want  string
	}{
		{"text argument", "", []string{"send", "-b", "agent", "hello there"}, "send agent hello there"},
		{"stdin", "from stdin\n", []string{"send", "-b", "agent"}, "send agent from stdin"},
		{"text that looks like a flag", "", []string{"send", "-b", "agent", "--", "-v"}, "send agent -v"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := &rex.FakeClient{}
			code, out, _ := runApp(client, tt.stdin, tt.args...)
			if code != exitOK || out != "" {
				t.Errorf("got exit %d and %q", code, out)
			}
			assertCalls(t, client, tt.want, "send_key agent enter")
		})
	}
}

func TestSend_WaitNeedsAWorkingSeenAfterTheSend(t *testing.T) {
	t.Parallel()
	client := &rex.FakeClient{
		PaneResult: testPane,
		Records:    map[string][]rex.Record{testPane.BlockID: {record("idle", 1)}},
		Events:     []rex.Event{changed(testPane.BlockID, record("idle", 1))},
		SendKeyEvents: []rex.Event{
			changed("block:other", record("working", 2)),
			changed(testPane.BlockID, rex.Record{ID: "sub", State: "working", UpdatedAt: at(2)}),
			changed(testPane.BlockID, record("working", 3)),
			changed(testPane.BlockID, rex.Record{State: "blocked", Kind: "permission", Msg: "Run tests?", UpdatedAt: at(4)}),
		},
	}
	code, out, _ := runApp(client, "", "send", "--wait", "hello")
	if code != exitOK || out != "blocked permission: Run tests?\n" {
		t.Errorf("got exit %d and %q", code, out)
	}
	assertCalls(t, client, "pane ", "watch session:work", "send block:agent hello", "send_key block:agent enter")
}

func TestSend_WaitPaneGoingAwayGivesExit3(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		events []rex.Event
	}{
		{"before working", []rex.Event{closed(testPane.BlockID)}},
		{"while working", []rex.Event{changed(testPane.BlockID, record("working", 2)), removed(testPane.BlockID, "child_exited", "")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := &rex.FakeClient{PaneResult: testPane, SendKeyEvents: tt.events}
			code, out, _ := runApp(client, "", "send", "--wait", "hello")
			if code != exitNotFound || out != "exited\n" {
				t.Errorf("got exit %d and %q, want exit %d and exited", code, out, exitNotFound)
			}
		})
	}
}

func TestSend_PassesThroughRexExitCodes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*rex.FakeClient)
		args  []string
		want  int
	}{
		{"send not found", func(c *rex.FakeClient) { c.SendErr = &rex.ExitError{Code: 3} }, []string{"send", "hi"}, 3},
		{"send unreachable", func(c *rex.FakeClient) { c.SendErr = &rex.ExitError{Code: 4} }, []string{"send", "hi"}, 4},
		{"send invalid timeout", func(c *rex.FakeClient) { c.SendErr = &rex.ExitError{Code: 2} }, []string{"send", "--timeout", "soon", "hi"}, 2},
		{"key not found", func(c *rex.FakeClient) { c.SendKeyErr = &rex.ExitError{Code: 3} }, []string{"send", "hi"}, 3},
		{"wait pane not found", func(c *rex.FakeClient) { c.PaneErr = &rex.ExitError{Code: 3} }, []string{"send", "--wait", "hi"}, 3},
		{"wait unreachable", func(c *rex.FakeClient) { c.WatchErr = &rex.ExitError{Code: 4} }, []string{"send", "--wait", "hi"}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := &rex.FakeClient{PaneResult: testPane}
			tt.setup(client)
			code, _, _ := runApp(client, "", tt.args...)
			if code != tt.want {
				t.Errorf("exit = %d, want %d", code, tt.want)
			}
		})
	}
}
