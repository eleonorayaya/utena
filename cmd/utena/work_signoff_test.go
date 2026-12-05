package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	aSignOff       = `{"id":"ut-g1","title":"Ship it?","status":"open","issue_type":"gate","await_type":"human","await_id":"docs/plan.md","labels":["sign-off"]}`
	anAnsweredGate = `{"id":"ut-g1","title":"Ship it?","status":"closed","issue_type":"gate","labels":["sign-off"],"close_reason":"changes: fix it","metadata":{"signoff":{"answer":"changes","text":"fix it","by":"owner"}}}`
)

func TestWorkWait_SignOffMakesTheGateThenLabelsIt(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	showTask(p, "task")
	p.shim.ReplyFor("gate", `{"id":"ut-g1"}`, "", 0)

	code, stdout, stderr := p.run("work", "wait", "ut-1.1", "Ship it?", "--sign-off")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-g1\n", stdout)
	assert.Equal(t, p.call("owner", "label", "add", "ut-g1", "sign-off"), p.args()[2])
}

func TestWorkClose_AnswerWritesTheMetadataThenCloses(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(aSignOff), "", 0)

	code, stdout, stderr := p.run("work", "close", "ut-g1", "--answer", "changes", "--reason", "fix it")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-g1", "--json", "--readonly"),
		p.call("owner", "update", "ut-g1", "--metadata", `{"signoff":{"answer":"changes","text":"fix it","by":"owner"}}`),
		p.call("owner", "close", "ut-g1", "--reason=changes: fix it"),
	}, p.args())
}

func TestWorkClose_AnswerOfAnOrdinaryTaskOrAnAnsweredOneExits1(t *testing.T) {
	t.Parallel()
	tests := map[string]struct{ shown, msg string }{
		"a task":      {list(item("ut-1.1", "T", "task", "open", "", "ut-1", "project:alpha")), "ut-1.1 is not a sign-off"},
		"an answered": {list(anAnsweredGate), "ut-g1 is already answered"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("show", tc.shown, "", 0)
			id := "ut-g1"
			if name == "a task" {
				id = "ut-1.1"
			}

			code, _, stderr := p.run("work", "close", id, "--answer", "approved")

			assert.Equal(t, 1, code, stderr)
			assert.Contains(t, stderr, tc.msg)
			assert.Len(t, p.args(), 1)
		})
	}
}

func TestWorkClose_AnswerUsageErrorsMakeNoBdCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"an unknown answer":      {"work", "close", "ut-g1", "--answer", "yes"},
		"changes with no reason": {"work", "close", "ut-g1", "--answer", "changes"},
		"rejected, no reason":    {"work", "close", "ut-g1", "--answer", "rejected"},
		"with --force":           {"work", "close", "ut-g1", "--answer", "approved", "--force"},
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

func TestWorkShow_ASignOffPrintsItsAnswer(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(anAnsweredGate), "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-g1")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "close reason: changes: fix it\nanswer: changes\nanswer text: fix it\n")

	code, stdout, _ = p.run("work", "show", "ut-g1", "--json")
	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, `"answer":{"answer":"changes","text":"fix it","by":"owner"}`)
}

func TestWorkLs_SignOffListsTheOpenQuestions(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(
		item("ut-1", "Piece", "epic", "open", "", "", "project:alpha"),
		rawTask("ut-1.1", "Build", "open", "ut-1", "ut-g1", "ut-g2"),
		aSignOff,
		aBareGate,
	), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--sign-off")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ID     ASKED     ARTIFACT      FOR\nut-g1  Ship it?  docs/plan.md  Build (ut-1.1)\n", stdout)
}

func TestWorkLs_SignOffAsAnAgentWithGoalsListsOnlyTheSignOffsUnderThem(t *testing.T) {
	t.Parallel()
	p := scopeWorld(t)
	other := strings.NewReplacer("ut-g1", "ut-g3", "Ship it?", "Elsewhere?").Replace(aSignOff)
	p.shim.ReplyFor("list", list(
		item("ut-1", "Piece one", "epic", "open", "", "", "project:alpha"),
		rawTask("ut-1.1", "Build", "open", "ut-1", "ut-g1"),
		rawTask("ut-3.1", "Other work", "open", "ut-3", "ut-g3"),
		aSignOff,
		other,
	), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--sign-off", "-w", "ws", "--as", "impl")

	assert.Equal(t, 0, code)
	assert.Equal(t, "ID     ASKED     ARTIFACT      FOR\nut-g1  Ship it?  docs/plan.md  Build (ut-1.1)\n", stdout)
	assert.Equal(t, "utena: work ls: showing only the pieces given to workspace ws\n", stderr)
}

func TestWorkLs_SignOffWithNothingOpenPrintsNothing(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", "[]", "", 0)

	code, stdout, stderr := p.run("work", "ls", "--sign-off")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
}

func TestWorkLs_SignOffRefusesOtherFilters(t *testing.T) {
	t.Parallel()
	for _, other := range [][]string{{"--tag", "x"}, {"--all"}, {"--ready"}, {"--blocked"}, {"--mine"}, {"--json"}} {
		t.Run(other[0], func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, _ := p.run(append([]string{"work", "ls", "--sign-off"}, other...)...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			p.noCalls()
		})
	}
}
