package main

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

func statusClient() *rex.FakeClient {
	return &rex.FakeClient{
		BlockList: []rex.Block{
			{ID: "block:01-aaaaaa", Label: "agent", Creator: rex.TerminalCreator},
			{ID: "block:01-bbbbbb", Label: "builder", Creator: rex.TerminalCreator},
			{ID: "block:01-cccccc", Label: "", Creator: rex.TerminalCreator},
			{ID: "block:01-dddddd", Label: "gone", Creator: rex.TerminalCreator},
			{ID: "block:01-eeeeee", Label: "files", Creator: "com.superlogical.fs"},
		},
		Records: map[string][]rex.Record{
			"block:01-aaaaaa": {{State: "idle", Msg: "Ready", UpdatedAt: at(1)}},
			"block:01-bbbbbb": {{State: "working", Msg: "Compiling", UpdatedAt: at(1)}, {ID: "test", State: "blocked", UpdatedAt: at(1)}},
		},
		StatusErr: map[string]error{"block:01-dddddd": &rex.ExitError{Code: 3}},
	}
}

func TestStatus_Output(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"text", []string{"status", "-s", "work"}, "" +
			"ID      LABEL    ACTIVITY  MSG\n" +
			"aaaaaa  agent    idle      Ready\n" +
			"bbbbbb  builder  working   Compiling\n" +
			"cccccc  -        unknown   -\n" +
			"dddddd  gone     exited    -\n" +
			"eeeeee  files    unknown   -\n"},
		{"json", []string{"status", "-s", "work", "--json"}, `[` +
			`{"block_id":"block:01-aaaaaa","label":"agent","activity":"idle","msg":"Ready"},` +
			`{"block_id":"block:01-bbbbbb","label":"builder","activity":"working","msg":"Compiling"},` +
			`{"block_id":"block:01-cccccc","label":"","activity":"unknown"},` +
			`{"block_id":"block:01-dddddd","label":"gone","activity":"exited"},` +
			`{"block_id":"block:01-eeeeee","label":"files","activity":"unknown"}` +
			"]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := statusClient()
			code, out, _ := runApp(client, "", tt.args...)
			if code != exitOK || out != tt.want {
				t.Errorf("got exit %d and\n%s\nwant\n%s", code, out, tt.want)
			}
			assertCalls(t, client, "blocks work",
				"program_status block:01-aaaaaa", "program_status block:01-bbbbbb",
				"program_status block:01-cccccc", "program_status block:01-dddddd")
		})
	}
}

func TestStatus_EmptySessionAsJSON(t *testing.T) {
	t.Parallel()
	code, out, _ := runApp(&rex.FakeClient{}, "", "status", "--json")
	if code != exitOK || out != "[]\n" {
		t.Errorf("got exit %d and %q", code, out)
	}
}

func TestStatus_PassesThroughRexExitCodes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*rex.FakeClient)
		want  int
	}{
		{"session not found", func(c *rex.FakeClient) { c.BlocksErr = &rex.ExitError{Code: 3} }, 3},
		{"unreachable", func(c *rex.FakeClient) { c.BlocksErr = &rex.ExitError{Code: 4} }, 4},
		{"invalid command line", func(c *rex.FakeClient) { c.BlocksErr = &rex.ExitError{Code: 2} }, 2},
		{"unreachable reading a pane", func(c *rex.FakeClient) {
			c.StatusErr["block:01-aaaaaa"] = &rex.ExitError{Code: 4}
		}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := statusClient()
			tt.setup(client)
			code, out, _ := runApp(client, "", "status")
			if code != tt.want || out != "" {
				t.Errorf("got exit %d and %q, want exit %d", code, out, tt.want)
			}
		})
	}
}
