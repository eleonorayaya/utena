package main

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	severalBlocks = "0e6f0c1a-5b8e-4c7e-9a41-2f3d8b6c1a01"
	toolCalls     = "0e6f0c1a-5b8e-4c7e-9a41-2f3d8b6c1a02"
	stillWorking  = "0e6f0c1a-5b8e-4c7e-9a41-2f3d8b6c1a03"
)

func replyClient(conversation, state string) *rex.FakeClient {
	return &rex.FakeClient{
		PaneResult: testPane,
		Records:    map[string][]rex.Record{testPane.BlockID: {record(state, 1)}},
		Resume: map[string][]rex.ResumeRecord{testPane.BlockID: {
			{Program: "claude", Chosen: false, Command: []string{"claude", "--resume", "not-chosen"}},
			{Program: "claude", Chosen: true, Command: []string{"claude", "--resume", conversation}},
		}},
	}
}

func TestReply_PrintsLastReply(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		conversation string
		args         []string
		want         string
	}{
		{"several text blocks", severalBlocks, nil, "First part.\n\nSecond part.\n"},
		{"tool calls in the final turn", toolCalls, nil, "Found it in file.go.\n"},
		{"as json", severalBlocks, []string{"--json"}, `{"reply":"First part.\n\nSecond part."}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := replyClient(tt.conversation, "done")
			code, out, errOut := runApp(client, "", append([]string{"reply", "-b", "agent"}, tt.args...)...)
			if code != exitOK || out != tt.want {
				t.Errorf("got exit %d and %q (stderr %q), want %q", code, out, errOut, tt.want)
			}
			assertCalls(t, client, "pane agent", "program_resume_records block:agent", "program_status block:agent")
		})
	}
}

func TestReply_WorkingAgent(t *testing.T) {
	t.Parallel()
	code, out, errOut := runApp(replyClient(stillWorking, activityWorking), "", "reply")
	if code != exitWorking || out != "Working on it.\n" || errOut == "" {
		t.Errorf("got exit %d, %q and %q", code, out, errOut)
	}
}

func TestReply_NotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		resume []rex.ResumeRecord
	}{
		{"no resume record", nil},
		{"no chosen claude record", []rex.ResumeRecord{
			{Program: "claude", Chosen: false, Command: []string{"claude", "--resume", severalBlocks}},
			{Program: "codex", Chosen: true, Command: []string{"codex", "resume", severalBlocks}},
		}},
		{"no conversation id", []rex.ResumeRecord{{Program: "claude", Chosen: true, Command: []string{"claude", "--resume"}}}},
		{"transcript missing", []rex.ResumeRecord{{Program: "claude", Chosen: true, Command: []string{"claude", "--resume", "0e6f0c1a-0000-0000-0000-000000000000"}}}},
		{"id outside the projects", []rex.ResumeRecord{{Program: "claude", Chosen: true, Command: []string{"claude", "--resume", "../-Users-x-alpha/" + severalBlocks}}}},
		{"id as a pattern", []rex.ResumeRecord{{Program: "claude", Chosen: true, Command: []string{"claude", "--resume", "*"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := replyClient(severalBlocks, "done")
			client.Resume[testPane.BlockID] = tt.resume
			code, out, errOut := runApp(client, "", "reply")
			if code != exitNotFound || out != "" || errOut == "" {
				t.Errorf("got exit %d, %q and %q, want exit %d", code, out, errOut, exitNotFound)
			}
		})
	}
}

func TestReply_PassesThroughRexExitCodes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*rex.FakeClient)
		want  int
	}{
		{"pane not found", func(c *rex.FakeClient) { c.PaneErr = &rex.ExitError{Code: 3} }, 3},
		{"unreachable", func(c *rex.FakeClient) {
			c.ResumeErr = map[string]error{testPane.BlockID: &rex.ExitError{Code: 4}}
		}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := replyClient(severalBlocks, "done")
			tt.setup(client)
			code, out, _ := runApp(client, "", "reply")
			if code != tt.want || out != "" {
				t.Errorf("got exit %d and %q, want exit %d", code, out, tt.want)
			}
		})
	}
}
