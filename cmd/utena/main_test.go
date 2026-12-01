package main

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

var testPane = rex.Pane{SessionID: "session:work", BlockID: "block:agent"}

func runApp(client rex.Client, stdin string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := newApp(client, os.DirFS("testdata/projects"), strings.NewReader(stdin), &stdout, &stderr).run(context.Background(), args)
	return code, stdout.String(), stderr.String()
}

func at(sec int) time.Time {
	return time.Date(2026, 11, 30, 12, 0, sec, 0, time.UTC)
}

func record(state string, sec int) rex.Record {
	return rex.Record{State: state, UpdatedAt: at(sec)}
}

func changed(block string, r rex.Record) rex.Event {
	return rex.Event{Type: rex.StatusChanged, SessionID: testPane.SessionID, BlockID: block, Record: r}
}

func removed(block, reason string, ids ...string) rex.Event {
	return rex.Event{Type: rex.StatusRemoved, SessionID: testPane.SessionID, BlockID: block, RemovedIDs: ids, Reason: reason}
}

func closed(block string) rex.Event {
	return rex.Event{Type: rex.BlockClosed, SessionID: testPane.SessionID, BlockID: block}
}

func assertCalls(t *testing.T, client *rex.FakeClient, want ...string) {
	t.Helper()
	if got := client.Calls(); !slices.Equal(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestApp_RejectsBadCommandLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
	}{
		{"no command", nil},
		{"unknown command", []string{"nope"}},
		{"unknown flag", []string{"wait", "--nope"}},
		{"wait with an argument", []string{"wait", "extra"}},
		{"negative for", []string{"wait", "--for", "-1s"}},
		{"bad for", []string{"wait", "--for", "soon"}},
		{"send with two texts", []string{"send", "one", "two"}},
		{"status with an argument", []string{"status", "extra"}},
		{"reply with an argument", []string{"reply", "extra"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := &rex.FakeClient{}
			code, _, _ := runApp(client, "", tt.args...)
			if code != exitUsage {
				t.Errorf("exit = %d, want %d", code, exitUsage)
			}
			assertCalls(t, client)
		})
	}
}
