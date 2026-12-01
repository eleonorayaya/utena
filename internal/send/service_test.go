package send_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
)

const (
	paneE1  = "block:01a23054-1054-72c3-a30b-525afd3c29bb"
	paneE4  = "block:01a23054-ccd4-714c-b870-578ef740fa2b"
	paneE6  = "block:01a23057-81f0-77e7-82fc-a77a6d003119"
	paneE13 = "block:01a230b8-f8e9-7ee8-8b38-54f7db3e92cb"
	pidE7   = 78387
)

type harness struct {
	t              *testing.T
	runner         *rex.FakeRunner
	proc           *rex.FakeProcess
	service        *send.Service
	inspect        []byte
	onSend         func()
	fail           map[string]error
	sendCalls      int
	consumedAtSend int
}

func newHarness(t *testing.T, blockID string, pid int) *harness {
	t.Helper()
	h := &harness{t: t, proc: rex.NewFakeProcess(pid), fail: map[string]error{}}
	h.runner = &rex.FakeRunner{Proc: h.proc, OnRun: h.onRun}
	h.service = send.NewService(rex.NewClient(h.runner))
	h.inspect = []byte(`{"session_id":"session:01a23053-ff40-736b-b512-be5f63c36586","block":{"block_id":"` + blockID + `","label":"agent"}}`)
	return h
}

func command(args []string) string {
	i := 0
	for i < len(args) {
		switch args[i] {
		case "--autostart=false":
			i++
		case "-S":
			i += 2
		default:
			return args[i]
		}
	}
	return ""
}

func (h *harness) onRun(args []string) ([]byte, error) {
	cmd := command(args)
	if err := h.fail[cmd]; err != nil {
		return nil, err
	}
	switch cmd {
	case "block":
		return h.inspect, nil
	case "send":
		h.sendCalls++
		h.consumedAtSend = h.proc.Consumed()
		if h.onSend != nil {
			h.onSend()
		}
	}
	return nil, nil
}

func (h *harness) push(names ...string) {
	h.t.Helper()
	for _, name := range names {
		h.proc.Push(rex.Fixture(h.t, name))
	}
}

func (h *harness) run(req send.Request) (send.Result, error) {
	h.t.Helper()
	if req.Pane == "" {
		req.Pane = "agent"
	}
	if req.Text == "" {
		req.Text = "reply with just the word ok"
	}
	if req.For == 0 {
		req.For = 30 * time.Second
	}
	return h.service.Run(context.Background(), req)
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	var sendErr *send.Error
	if !errors.As(err, &sendErr) {
		t.Fatalf("want a send error, got %v", err)
	}
	return sendErr.Code
}

func TestService_Run_ReportsHowTheAgentStopped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pane    string
		after   []string
		want    send.Result
		wantExt int
	}{
		{"done", paneE1, []string{"e1-working-root", "e1-title-changed", "e1-done-root"}, send.Result{State: "done"}, 0},
		{"blocked", paneE1, []string{"e3-working-root", "e3-child-working", "e3-blocked-permission"}, send.Result{State: "blocked", Kind: "permission", Msg: "allow network: example.com"}, 6},
		{"error", paneE13, []string{"e13-working-root", "e13-error-root"}, send.Result{State: "error", Msg: "API Error: Connection refused — a firewall or proxy may be blocking it (ECONNREFUSED)"}, 7},
		{"idle", paneE6, []string{"e6-working-root", "e6-idle"}, send.Result{State: "idle"}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, tc.pane, pidE7)
			h.push("e7-client-connected")
			h.onSend = func() { h.push(tc.after...) }

			got, err := h.run(send.Request{})
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if got != tc.want || got.ExitCode() != tc.wantExt {
				t.Fatalf("got %+v with exit %d, want %+v with exit %d", got, got.ExitCode(), tc.want, tc.wantExt)
			}
			if !h.proc.Closed() {
				t.Fatal("the event stream was left open")
			}
		})
	}
}

func TestService_Run_IgnoresRecordsReadBeforeTheSend(t *testing.T) {
	t.Parallel()

	h := newHarness(t, paneE1, pidE7)
	h.push("e7-client-connected", "e1-working-root", "e1-done-root")
	h.onSend = func() { h.push("e3-working-root", "e3-blocked-permission") }

	got, err := h.run(send.Request{})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got.State != "blocked" || got.ExitCode() != 6 {
		t.Fatalf("got %+v", got)
	}
}

func TestService_Run_StartupIdleDoesNotEndTheWait(t *testing.T) {
	t.Parallel()

	h := newHarness(t, paneE6, pidE7)
	h.push("e7-client-connected", "e6-idle")
	h.onSend = func() { h.push("e6-idle", "e6-working-root", "e6-child-working", "e6-child-removed", "e6-done-root") }

	got, err := h.run(send.Request{})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got.State != "done" {
		t.Fatalf("got %+v", got)
	}
}

func TestService_Run_SendsNothingUntilItsOwnClientConnected(t *testing.T) {
	t.Parallel()

	h := newHarness(t, paneE1, pidE7)
	h.push("e1-working-root", "e7-client-connected")
	h.onSend = func() { h.push("e1-working-root", "e1-done-root") }

	if _, err := h.run(send.Request{}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if h.sendCalls != 1 || h.consumedAtSend != 2 {
		t.Fatalf("send called %d times after reading %d lines, want once after 2", h.sendCalls, h.consumedAtSend)
	}
	calls := h.runner.Calls()
	if got := command(calls[1]); got != "events" {
		t.Fatalf("second call is %q, want events", got)
	}
	if want := []string{"--autostart=false", "events", "-s", "session:01a23053-ff40-736b-b512-be5f63c36586", "--json"}; !slices.Equal(calls[1], want) {
		t.Fatalf("got %v, want %v", calls[1], want)
	}
}

func TestService_Run_AnotherClientsConnectDoesNotOpenTheGate(t *testing.T) {
	t.Parallel()

	h := newHarness(t, paneE1, 11111)
	h.push("e7-client-connected")

	_, err := h.run(send.Request{For: 50 * time.Millisecond})

	if got := exitCode(t, err); got != 5 {
		t.Fatalf("got exit %d, want 5", got)
	}
	if h.sendCalls != 0 {
		t.Fatalf("sent %d times before the gate opened", h.sendCalls)
	}
	if !h.proc.Closed() {
		t.Fatal("the event stream was left open")
	}
}

func TestService_Run_IgnoresChildRecordsAndOtherPanes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		after []string
		want  string
	}{
		{"child record does not start the wait", []string{"e3-child-working", "e3-blocked-permission", "e3-child-removed", "e1-working-root", "e1-done-root"}, "done"},
		{"records from another pane do not count", []string{"e6-working-root", "e6-done-root", "e3-child-working", "e3-child-removed", "e3-working-root", "e3-blocked-permission"}, "blocked"},
		{"another pane closing does not end the wait", []string{"e4-block-closed", "e4-child-exited", "e1-working-root", "e1-done-root"}, "done"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, paneE1, pidE7)
			h.push("e7-client-connected")
			h.onSend = func() { h.push(tc.after...) }

			got, err := h.run(send.Request{})
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if got.State != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
		})
	}
}

func TestService_Run_PaneClosingOrExitingGivesNotFound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		pane  string
		after []string
	}{
		{"block closed", paneE1, []string{"e1-working-root", "e6-block-closed"}},
		{"block closed before working", paneE1, []string{"e6-block-closed"}},
		{"child exited", paneE4, []string{"e4-child-exited"}},
		{"child exited then closed", paneE4, []string{"e4-child-exited", "e4-block-closed"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, tc.pane, pidE7)
			h.push("e7-client-connected")
			h.onSend = func() { h.push(tc.after...) }

			_, err := h.run(send.Request{})

			if got := exitCode(t, err); got != 3 {
				t.Fatalf("got exit %d, want 3", got)
			}
		})
	}
}

func TestService_Run_ForRunningOutGivesTimeout(t *testing.T) {
	t.Parallel()

	h := newHarness(t, paneE1, pidE7)
	h.push("e7-client-connected")
	h.onSend = func() { h.push("e1-working-root") }

	_, err := h.run(send.Request{For: 50 * time.Millisecond})

	if got := exitCode(t, err); got != 5 {
		t.Fatalf("got exit %d, want 5", got)
	}
	if !h.proc.Closed() {
		t.Fatal("the event stream was left open")
	}
}

func TestService_Run_StreamEndingGivesRexFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		prep func(h *harness)
	}{
		{"during the wait", func(h *harness) {
			h.push("e7-client-connected")
			h.onSend = func() { h.push("e1-working-root"); h.proc.End(nil) }
		}},
		{"before it is live", func(h *harness) { h.proc.End(nil) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, paneE1, pidE7)
			tc.prep(h)

			_, err := h.run(send.Request{})

			if got := exitCode(t, err); got != 4 {
				t.Fatalf("got exit %d, want 4", got)
			}
		})
	}
}

func TestService_Run_MapsRexExitCodes(t *testing.T) {
	t.Parallel()

	stages := map[string]func(h *harness, err error){
		"block inspect": func(h *harness, err error) {
			h.fail["block"] = err
		},
		"rex events": func(h *harness, err error) {
			h.proc.End(err)
		},
		"rex events at start": func(h *harness, err error) {
			h.runner.StartErr = err
		},
		"rex send": func(h *harness, err error) {
			h.push("e7-client-connected")
			h.fail["send"] = err
		},
		"send-key": func(h *harness, err error) {
			h.push("e7-client-connected")
			h.fail["send-key"] = err
		},
	}
	codes := map[int]int{1: 4, 2: 2, 3: 3, 4: 4, 6: 4}
	for stage, inject := range stages {
		for status, want := range codes {
			t.Run(stage+" exit "+strconv.Itoa(status), func(t *testing.T) {
				t.Parallel()
				h := newHarness(t, paneE1, pidE7)
				inject(h, &rex.ExitError{Status: status, Stderr: "rex said no\n"})

				_, err := h.run(send.Request{For: 5 * time.Second})

				if got := exitCode(t, err); got != want {
					t.Fatalf("got exit %d, want %d: %v", got, want, err)
				}
			})
		}
	}
}

func TestService_Run_SendKeyFailingLeavesTheTextTypedAndDoesNotWait(t *testing.T) {
	t.Parallel()

	h := newHarness(t, paneE1, pidE7)
	h.push("e7-client-connected")
	h.fail["send-key"] = &rex.ExitError{Status: 3, Stderr: "block target \"agent\" not found"}
	h.onSend = func() { h.push("e1-working-root", "e1-done-root") }

	_, err := h.run(send.Request{For: 5 * time.Second})

	if got := exitCode(t, err); got != 3 {
		t.Fatalf("got exit %d, want 3", got)
	}
	if want := "typed but not submitted"; !strings.Contains(err.Error(), want) {
		t.Fatalf("message %q lacks %q", err.Error(), want)
	}
	if h.proc.Consumed() != 1 {
		t.Fatalf("read %d lines, the wait should not have started", h.proc.Consumed())
	}
}

func TestService_Run_PassesScopeAndTextThrough(t *testing.T) {
	t.Parallel()

	h := newHarness(t, paneE1, pidE7)
	h.push("e7-client-connected")
	h.onSend = func() { h.push("e1-working-root", "e1-done-root") }

	_, err := h.run(send.Request{
		Target: rex.Target{Session: "work", Server: "host1"},
		Pane:   "agent",
		Text:   "-foo",
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	want := [][]string{
		{"--autostart=false", "-S", "host1", "block", "inspect", "-s", "work", "--json", "--", "agent"},
		{"--autostart=false", "-S", "host1", "events", "-s", "session:01a23053-ff40-736b-b512-be5f63c36586", "--json"},
		{"--autostart=false", "-S", "host1", "send", "-s", "work", "-b", "agent", "--", "-foo"},
		{"--autostart=false", "-S", "host1", "send-key", "-s", "work", "-b", "agent", "enter"},
	}
	got := h.runner.Calls()
	if len(got) != len(want) {
		t.Fatalf("got %d calls: %v", len(got), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("call %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestResult_ExitCode(t *testing.T) {
	t.Parallel()

	tests := map[string]int{"done": 0, "idle": 0, "blocked": 6, "error": 7, "mystery": 4, "": 4}
	for state, want := range tests {
		if got := (send.Result{State: state}).ExitCode(); got != want {
			t.Errorf("state %q: got %d, want %d", state, got, want)
		}
	}
}
