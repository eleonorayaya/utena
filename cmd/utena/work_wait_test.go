package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	aGate     = `{"id":"ut-g1","title":"Legal review","status":"open","issue_type":"gate","await_type":"human","await_id":"https://example.test/1"}`
	aBareGate = `{"id":"ut-g2","title":"Ask Sam","status":"open","issue_type":"gate","await_type":"human"}`
)

func TestWorkWait_MakesAHumanGateAndPrintsItsID(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args []string
		gate []string
	}{
		"with a link": {[]string{"--link", "https://example.test/1"}, []string{"gate", "create", "--type", "human", "--blocks", "ut-1.1", "--title=Legal review", "--await-id=https://example.test/1", "--json"}},
		"no link":     {nil, []string{"gate", "create", "--type", "human", "--blocks", "ut-1.1", "--title=Legal review", "--json"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			showTask(p, "task")
			p.shim.ReplyFor("gate", `{"id":"ut-g1"}`, "", 0)

			code, stdout, stderr := p.run(append([]string{"work", "wait", "ut-1.1", "Legal review"}, tc.args...)...)

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "ut-g1\n", stdout)
			assert.Equal(t, [][]string{p.call("owner", "show", "ut-1.1", "--json", "--readonly"), p.call("owner", tc.gate...)}, p.args())
		})
	}
}

func TestWorkWait_AnAgentCallerActsAsItself(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")
	showTask(p, "task")
	p.shim.ReplyFor("gate", `{"id":"ut-g1"}`, "", 0)

	code, stdout, stderr := p.run("work", "wait", "ut-1.1", "Legal review", "-w", "ws", "--as", "impl")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-g1\n", stdout)
	assert.Equal(t, "ws.impl", p.shim.Calls()[1].Args[1])
}

func TestWorkWait_APieceIsRefusedWithNoGate(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	showTask(p, "epic")

	code, stdout, stderr := p.run("work", "wait", "ut-1.1", "Legal review")

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "a wait goes with a task, and ut-1.1 is a piece")
	assert.Equal(t, [][]string{p.call("owner", "show", "ut-1.1", "--json", "--readonly")}, p.args())
}

func TestWorkWait_UsageErrorsMakeNoBdCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"no text":            {"work", "wait", "ut-1.1"},
		"no operands":        {"work", "wait"},
		"three operands":     {"work", "wait", "ut-1.1", "T", "x"},
		"a bad ID":           {"work", "wait", "bad id", "T"},
		"an empty text":      {"work", "wait", "ut-1.1", ""},
		"a multi-line text":  {"work", "wait", "ut-1.1", "a\nb"},
		"an empty link":      {"work", "wait", "ut-1.1", "T", "--link", ""},
		"a multi-line link":  {"work", "wait", "ut-1.1", "T", "--link", "a\nb"},
		"half a caller pair": {"work", "wait", "ut-1.1", "T", "-w", "ws"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, _ := p.run(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			p.noCalls()
		})
	}
}

func TestWorkLs_ATaskWaitingOnAGateShowsItsTextAndLink(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(
		item("ut-1", "Piece", "epic", "open", "", "", "project:alpha"),
		rawTask("ut-1.1", "Build", "open", "ut-1", "ut-g1"),
		rawTask("ut-1.2", "Ship", "open", "ut-1", "ut-g2"),
	), "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-g1", "ut-g2"}, list(aGate, aBareGate), "", 0)

	code, stdout, stderr := p.run("work", "ls")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "waiting    Build  -       Legal review [https://example.test/1] (ut-g1)  alpha")
	assert.Contains(t, stdout, "waiting    Ship   -       Ask Sam (ut-g2)")
}

func TestWorkLs_JSONCarriesAGatesKindAndLinkInWaitingOn(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(rawTask("ut-1.1", "Build", "open", "ut-1", "ut-g1", "ut-g2")), "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-g1", "ut-g2"}, list(aGate, aBareGate), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--json")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, `"waiting_on":[{"id":"ut-g1","title":"Legal review","type":"gate","status":"open","projects":[],"tags":[],"after":[],"await_type":"human","await_id":"https://example.test/1"},{"id":"ut-g2","title":"Ask Sam","type":"gate","status":"open","projects":[],"tags":[],"after":[],"await_type":"human"}]`)
}

func TestWorkShow_AfterNamesAGateByItsTextAndLink(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", `[{"id":"ut-1.1","title":"Build","status":"open","issue_type":"task","labels":["project:alpha"],"parent":"ut-1","dependencies":[{"id":"ut-g1","dependency_type":"blocks","status":"open"}]}]`, "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-g1"}, list(aGate), "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.1")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "after: ut-g1 (Legal review [https://example.test/1])\n")
}

func TestWorkClose_AGateIsClosedLikeAnyItem(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")

	code, stdout, stderr := p.run("work", "close", "ut-g1", "--reason", "legal replied")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{p.call("owner", "close", "ut-g1", "--reason=legal replied")}, p.args())
}
