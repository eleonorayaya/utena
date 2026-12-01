package main

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
	"github.com/eleonorayaya/utena/internal/status"
)

type cli struct {
	runner *rex.FakeRunner
	proc   *rex.FakeProcess
	block  string
	stdout bytes.Buffer
	stderr bytes.Buffer
}

func newCLI(t *testing.T, after ...string) *cli {
	t.Helper()
	c := &cli{proc: rex.NewFakeProcess(78387), block: "block:01a23054-1054-72c3-a30b-525afd3c29bb"}
	c.proc.Push(rex.Fixture(t, "e7-client-connected"))
	c.runner = &rex.FakeRunner{
		Proc: c.proc,
		OnRun: func(args []string) ([]byte, error) {
			for _, arg := range args {
				switch arg {
				case "inspect":
					return []byte(`{"session_id":"session:01a23053-ff40-736b-b512-be5f63c36586","block":{"block_id":"` + c.block + `"}}`), nil
				case "send":
					for _, name := range after {
						c.proc.Push(rex.Fixture(t, name))
					}
				}
			}
			return nil, nil
		},
	}
	return c
}

func (c *cli) run(args ...string) int {
	client := rex.NewClient(c.runner)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return run(ctx, args, &c.stdout, &c.stderr, services{send: send.NewService(client), status: status.NewService(client)})
}

func TestRun_RejectsBadCommandLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{"no command", nil},
		{"unknown command", []string{"wait", "-b", "agent", "hi"}},
		{"missing -b", []string{"send", "hi"}},
		{"empty -b", []string{"send", "-b", "", "hi"}},
		{"missing text", []string{"send", "-b", "agent"}},
		{"empty text", []string{"send", "-b", "agent", ""}},
		{"two texts", []string{"send", "-b", "agent", "reply", "ok"}},
		{"unknown flag", []string{"send", "-b", "agent", "--bogus", "hi"}},
		{"bad duration", []string{"send", "-b", "agent", "--for", "soon", "hi"}},
		{"negative duration", []string{"send", "-b", "agent", "--for", "-1s", "hi"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newCLI(t)

			if got := c.run(tc.args...); got != 2 {
				t.Fatalf("got exit %d, want 2", got)
			}
			if calls := c.runner.Calls(); len(calls) != 0 {
				t.Fatalf("called rex: %v", calls)
			}
			if c.stdout.Len() != 0 {
				t.Fatalf("printed %q", c.stdout.String())
			}
		})
	}
}

func TestRun_PrintsTheState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		block  string
		after  []string
		stdout string
		code   int
	}{
		{"done", "", []string{"e1-working-root", "e1-done-root"}, "done\n", 0},
		{"blocked", "", []string{"e3-working-root", "e3-blocked-permission"}, "blocked\nkind: permission\nmsg: allow network: example.com\n", 6},
		{"error", "block:01a230b8-f8e9-7ee8-8b38-54f7db3e92cb", []string{"e13-working-root", "e13-error-root"}, "error\nmsg: API Error: Connection refused — a firewall or proxy may be blocking it (ECONNREFUSED)\n", 7},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newCLI(t, tc.after...)
			if tc.block != "" {
				c.block = tc.block
			}

			got := c.run("send", "-b", "agent", "--for", "30s", "reply with just the word ok")

			if got != tc.code || c.stdout.String() != tc.stdout {
				t.Fatalf("got exit %d and %q, want %d and %q (stderr %q)", got, c.stdout.String(), tc.code, tc.stdout, c.stderr.String())
			}
		})
	}
}

func TestRun_TextStartingWithDashReachesRexAfterDoubleDash(t *testing.T) {
	t.Parallel()

	c := newCLI(t, "e1-working-root", "e1-done-root")

	got := c.run("send", "-b", "agent", "-s", "work", "-S", "host1", "--", "-foo bar")

	if got != 0 {
		t.Fatalf("got exit %d (stderr %q)", got, c.stderr.String())
	}
	want := []string{"--autostart=false", "-S", "host1", "send", "-s", "work", "-b", "agent", "--", "-foo bar"}
	found := false
	for _, call := range c.runner.Calls() {
		if slices.Equal(call, want) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no call equal to %v in %v", want, c.runner.Calls())
	}
}

func TestRun_ReportsFailuresOnStderr(t *testing.T) {
	t.Parallel()

	c := newCLI(t)
	c.runner.OnRun = func([]string) ([]byte, error) {
		return nil, &rex.ExitError{Status: 3, Stderr: "block target \"agent\" not found\n"}
	}

	got := c.run("send", "-b", "agent", "hi")

	if got != 3 {
		t.Fatalf("got exit %d, want 3", got)
	}
	if want := "utena-next: resolve pane: block target \"agent\" not found\n"; c.stderr.String() != want {
		t.Fatalf("got %q, want %q", c.stderr.String(), want)
	}
}

func TestRun_ForRunningOutGivesFive(t *testing.T) {
	t.Parallel()

	c := newCLI(t)

	got := c.run("send", "-b", "agent", "--for", "50ms", "hi")

	if got != 5 {
		t.Fatalf("got exit %d, want 5 (stderr %q)", got, c.stderr.String())
	}
}
