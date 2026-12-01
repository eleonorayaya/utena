package main

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
	"github.com/eleonorayaya/utena/internal/status"
)

type pane struct {
	id     string
	label  string
	flavor string
	reply  []byte
	err    error
}

type statusCLI struct {
	runner *rex.FakeRunner
	stdout bytes.Buffer
	stderr bytes.Buffer
}

func terminal(id, label string, reply []byte) pane {
	return pane{id: id, label: label, flavor: rex.TerminalFlavor, reply: reply}
}

func newStatusCLI(t *testing.T, lsErr error, panes ...pane) *statusCLI {
	t.Helper()
	type entry struct {
		BlockID string `json:"block_id"`
		Label   string `json:"label"`
		Flavor  string `json:"flavor"`
	}
	var entries []entry
	for _, p := range panes {
		entries = append(entries, entry{p.id, p.label, p.flavor})
	}
	listing, err := json.Marshal(map[string]any{"blocks": entries})
	if err != nil {
		t.Fatalf("marshal listing: %v", err)
	}
	c := &statusCLI{}
	c.runner = &rex.FakeRunner{
		OnRun: func(args []string) ([]byte, error) {
			switch {
			case slices.Contains(args, "ls"):
				return listing, lsErr
			case slices.Contains(args, "call"):
				i := slices.Index(args, "-b")
				for _, p := range panes {
					if i < 0 || args[i+1] != p.id {
						continue
					}
					if p.flavor != rex.TerminalFlavor {
						t.Errorf("called program_status on %s, flavor %s", p.id, p.flavor)
					}
					return p.reply, p.err
				}
			}
			t.Errorf("unexpected rex call: %v", args)
			return nil, nil
		},
	}
	return c
}

func (c *statusCLI) run(args ...string) int {
	client := rex.NewClient(c.runner)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return run(ctx, args, &c.stdout, &c.stderr, services{send: send.NewService(client), status: status.NewService(client)})
}

func fixtureReply(t *testing.T, name string) []byte {
	t.Helper()
	return rex.Fixture(t, name)
}

func TestStatus_PrintsTheRootRecordOfEachPane(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		reply string
		want  string
	}{
		{"blocked with kind and msg, working child", "status-e2-blocked", "pane\tblocked\tpermission: approve Fetch: https://example.com\n"},
		{"working root with child", "status-e6-working", "pane\tworking\n"},
		{"idle", "status-e2-idle", "pane\tidle\n"},
		{"done", "status-done", "pane\tdone\n"},
		{"no records", "status-e3-empty", "pane\t-\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newStatusCLI(t, nil, terminal("block:1", "pane", fixtureReply(t, tc.reply)))

			if got := c.run("status"); got != 0 {
				t.Fatalf("got exit %d: %s", got, c.stderr.String())
			}
			if c.stdout.String() != tc.want {
				t.Fatalf("got %q, want %q", c.stdout.String(), tc.want)
			}
		})
	}
}

func TestStatus_PrintsPanesInListOrder(t *testing.T) {
	t.Parallel()
	c := newStatusCLI(t, nil,
		terminal("block:b", "shell", fixtureReply(t, "status-e3-empty")),
		terminal("block:a", "impl", fixtureReply(t, "status-e6-working")),
		terminal("block:c", "reviewer", fixtureReply(t, "status-e2-blocked")),
		terminal("block:d", "planner", fixtureReply(t, "status-done")),
	)

	if got := c.run("status"); got != 0 {
		t.Fatalf("got exit %d: %s", got, c.stderr.String())
	}
	want := "shell\t-\nimpl\tworking\nreviewer\tblocked\tpermission: approve Fetch: https://example.com\nplanner\tdone\n"
	if c.stdout.String() != want {
		t.Fatalf("got %q, want %q", c.stdout.String(), want)
	}
}

func TestStatus_CallsEachPaneByBlockID(t *testing.T) {
	t.Parallel()
	c := newStatusCLI(t, nil,
		terminal("block:one", "agent", fixtureReply(t, "status-done")),
		terminal("block:two", "agent", fixtureReply(t, "status-e2-idle")),
	)

	if got := c.run("status"); got != 0 {
		t.Fatalf("got exit %d: %s", got, c.stderr.String())
	}
	if want := "agent\tdone\nagent\tidle\n"; c.stdout.String() != want {
		t.Fatalf("got %q, want %q", c.stdout.String(), want)
	}
	calls := c.runner.Calls()
	if len(calls) != 3 {
		t.Fatalf("got calls %v", calls)
	}
	for i, id := range []string{"block:one", "block:two"} {
		args := calls[i+1]
		if j := slices.Index(args, "-b"); j < 0 || args[j+1] != id {
			t.Errorf("call %d: got %v, want -b %s", i+1, args, id)
		}
	}
}

func TestStatus_SkipsPanesThatClosed(t *testing.T) {
	t.Parallel()
	gone := &rex.ExitError{Status: 3, Stderr: "block target \"block:gone\" not found\n"}

	t.Run("one pane closed", func(t *testing.T) {
		t.Parallel()
		c := newStatusCLI(t, nil,
			terminal("block:a", "first", fixtureReply(t, "status-done")),
			pane{id: "block:gone", label: "gone", flavor: rex.TerminalFlavor, err: gone},
			terminal("block:c", "last", fixtureReply(t, "status-e2-idle")),
		)

		if got := c.run("status"); got != 0 {
			t.Fatalf("got exit %d: %s", got, c.stderr.String())
		}
		if want := "first\tdone\nlast\tidle\n"; c.stdout.String() != want {
			t.Fatalf("got %q, want %q", c.stdout.String(), want)
		}
	})

	t.Run("every pane closed", func(t *testing.T) {
		t.Parallel()
		c := newStatusCLI(t, nil,
			pane{id: "block:a", label: "a", flavor: rex.TerminalFlavor, err: gone},
			pane{id: "block:b", label: "b", flavor: rex.TerminalFlavor, err: gone},
		)

		if got := c.run("status"); got != 3 {
			t.Fatalf("got exit %d, want 3", got)
		}
		if c.stdout.Len() != 0 {
			t.Fatalf("stdout: %q", c.stdout.String())
		}
		if got, want := c.stderr.String(), gone.Stderr; got != want {
			t.Fatalf("stderr: %q", c.stderr.String())
		}
	})
}

func TestStatus_LeavesOutBlocksThatAreNotTerminals(t *testing.T) {
	t.Parallel()
	c := newStatusCLI(t, nil,
		terminal("block:a", "first", fixtureReply(t, "status-done")),
		pane{id: "block:fs", label: "files", flavor: "com.superlogical.fs.fs"},
		terminal("block:c", "last", fixtureReply(t, "status-e2-idle")),
	)

	if got := c.run("status"); got != 0 {
		t.Fatalf("got exit %d: %s", got, c.stderr.String())
	}
	if want := "first\tdone\nlast\tidle\n"; c.stdout.String() != want {
		t.Fatalf("got %q, want %q", c.stdout.String(), want)
	}
}

func TestStatus_OnlyNonTerminalBlocksPrintsNothing(t *testing.T) {
	t.Parallel()
	c := newStatusCLI(t, nil, pane{id: "block:fs", label: "files", flavor: "com.superlogical.fs.fs"})

	if got := c.run("status"); got != 0 {
		t.Fatalf("got exit %d: %s", got, c.stderr.String())
	}
	if c.stdout.Len() != 0 {
		t.Fatalf("stdout: %q", c.stdout.String())
	}
}

func TestStatus_ReadsOddReplies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		label string
		reply string
		want  string
	}{
		{
			"first of two roots",
			"pane",
			`{"records":[{"state":"done"},{"state":"working"}]}`,
			"pane\tdone\n",
		},
		{
			"blocked without kind or msg",
			"pane",
			`{"records":[{"state":"blocked"}]}`,
			"pane\tblocked\n",
		},
		{
			"blocked with only a kind",
			"pane",
			`{"records":[{"state":"blocked","kind":"permission"}]}`,
			"pane\tblocked\tpermission\n",
		},
		{
			"error with only a msg",
			"pane",
			`{"records":[{"state":"error","msg":"it broke"}]}`,
			"pane\terror\tit broke\n",
		},
		{
			"tabs and newlines in label and msg",
			"a\tb\nc",
			`{"records":[{"state":"error","msg":"x\ty\r\nz"}]}`,
			"a b c\terror\tx y  z\n",
		},
		{
			"unknown state",
			"pane",
			`{"records":[{"state":"sleeping","kind":"nap","msg":"zzz"}]}`,
			"pane\tidle\tnap: zzz\n",
		},
		{
			"only a child record",
			"pane",
			`{"records":[{"id":"x","state":"working"}]}`,
			"pane\t-\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newStatusCLI(t, nil, terminal("block:1", tc.label, []byte(tc.reply)))

			if got := c.run("status"); got != 0 {
				t.Fatalf("got exit %d: %s", got, c.stderr.String())
			}
			if c.stdout.String() != tc.want {
				t.Fatalf("got %q, want %q", c.stdout.String(), tc.want)
			}
		})
	}
}

func TestStatus_MapsRexFailuresToExitCodes(t *testing.T) {
	t.Parallel()

	codes := map[int]int{1: 4, 2: 2, 3: 3, 4: 4, 6: 4}
	for status, want := range codes {
		for _, stage := range []string{"block ls", "block call"} {
			if stage == "block call" && status == 3 {
				continue
			}
			t.Run(stage+" "+string(rune('0'+status)), func(t *testing.T) {
				t.Parallel()
				fail := &rex.ExitError{Status: status, Stderr: "rex said no\n"}
				var c *statusCLI
				if stage == "block ls" {
					c = newStatusCLI(t, fail, terminal("block:1", "pane", fixtureReply(t, "status-done")))
				} else {
					c = newStatusCLI(t, nil,
						terminal("block:0", "fine", fixtureReply(t, "status-done")),
						pane{id: "block:1", label: "pane", flavor: rex.TerminalFlavor, err: fail},
					)
				}

				if got := c.run("status"); got != want {
					t.Fatalf("got exit %d, want %d", got, want)
				}
				if c.stdout.Len() != 0 {
					t.Fatalf("stdout: %q", c.stdout.String())
				}
				if got, want := c.stderr.String(), fail.Stderr; got != want {
					t.Fatalf("stderr: got %q, want %q", got, want)
				}
			})
		}
	}
}

func TestStatus_PassesScopeToBothCalls(t *testing.T) {
	t.Parallel()
	c := newStatusCLI(t, nil, terminal("block:1", "pane", fixtureReply(t, "status-done")))

	if got := c.run("status", "-s", "work", "-S", "host1"); got != 0 {
		t.Fatalf("got exit %d: %s", got, c.stderr.String())
	}
	want := [][]string{
		{"--autostart=false", "-S", "host1", "block", "ls", "-s", "work", "--json"},
		{"--autostart=false", "-S", "host1", "block", "call", "-s", "work", "-b", "block:1", "program_status"},
	}
	got := c.runner.Calls()
	if len(got) != len(want) {
		t.Fatalf("got calls %v", got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("call %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestStatus_RejectsBadCommandLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{"argument", []string{"status", "agent"}},
		{"argument after flags", []string{"status", "-s", "work", "agent"}},
		{"unknown flag", []string{"status", "--bogus"}},
		{"-b", []string{"status", "-b", "agent"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newStatusCLI(t, nil)

			if got := c.run(tc.args...); got != 2 {
				t.Fatalf("got exit %d, want 2", got)
			}
			if calls := c.runner.Calls(); len(calls) != 0 {
				t.Fatalf("called rex: %v", calls)
			}
		})
	}
}
