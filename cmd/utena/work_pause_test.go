package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	pauseShowTask = `[{"id":"ut-1.2","title":"The task","status":"open","issue_type":"task","labels":["project:alpha"],"assignee":"ws.impl","dependencies":[{"id":"ut-g5","dependency_type":"blocks","status":"open"}]}]`
	pauseGateJSON = `[{"id":"ut-g5","title":"waiting for the vendor","status":"open","issue_type":"gate","await_type":"pause"}]`
)

func TestWorkPause_MakesThePauseAndPrintsItsID(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	showTask(p, "task")
	p.shim.ReplyFor("gate", `{"id":"ut-g5"}`, "", 0)

	code, stdout, stderr := p.run("work", "pause", "ut-1.1", "waiting for the vendor")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-g5\n", stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-1.1", "--json", "--readonly"),
		p.call("owner", "gate", "create", "--type", "pause", "--blocks", "ut-1.1", "--title=waiting for the vendor", "--json"),
	}, p.args())
}

func TestWorkPause_AnAgentPausesAsItselfAndOnAnyItem(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")
	showTask(p, "task")
	p.shim.ReplyFor("gate", `{"id":"ut-g5"}`, "", 0)

	code, _, stderr := p.runAs("ws", "impl", "work", "pause", "ut-1.1", "what is missing")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, p.call("ws.impl", "gate", "create", "--type", "pause", "--blocks", "ut-1.1", "--title=what is missing", "--json"), p.args()[1])
}

func TestWorkPause_ExitCodes(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args  []string
		reply string
		err   string
		code  int
		calls int
	}{
		"a bad id":         {[]string{"work", "pause", "bad id", "x"}, "", "", 2, 0},
		"no text":          {[]string{"work", "pause", "ut-1.1", ""}, "", "", 2, 0},
		"two lines":        {[]string{"work", "pause", "ut-1.1", "a\nb"}, "", "", 2, 0},
		"no arguments":     {[]string{"work", "pause", "ut-1.1"}, "", "", 2, 0},
		"an unknown id":    {[]string{"work", "pause", "ut-9", "x"}, "", "Issue ut-9 not found", 3, 1},
		"a closed item":    {[]string{"work", "pause", "ut-1.1", "x"}, `[{"id":"ut-1.1","title":"T","status":"closed","issue_type":"task"}]`, "", 1, 1},
		"already paused":   {[]string{"work", "pause", "ut-1.2", "x"}, pauseShowTask, "", 1, 2},
		"resume not there": {[]string{"work", "resume", "ut-1.1"}, `[{"id":"ut-1.1","title":"T","status":"open","issue_type":"task"}]`, "", 1, 1},
		"resume bad id":    {[]string{"work", "resume", "bad id"}, "", "", 2, 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			if tc.err != "" {
				p.shim.ReplyFor("show", "", tc.err, 1)
			} else if tc.reply != "" {
				p.shim.ReplyFor("show", tc.reply, "", 0)
				p.shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)
			}

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Len(t, p.args(), tc.calls)
		})
	}
}

func TestWorkResume_ClosesThePauseWithTheReason(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", pauseShowTask, "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)

	code, stdout, stderr := p.run("work", "resume", "ut-1.2", "--reason", "the vendor answered")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, p.call("owner", "close", "ut-g5", "--reason=the vendor answered"), p.args()[len(p.args())-1])
}

func TestWorkShow_APausedItemSaysSoBeforeTheHolder(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", pauseShowTask, "", 0)
	p.shim.ReplyWhen([]string{"show", "ut-g5"}, pauseGateJSON, "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "status: open\nstate: active\npaused: waiting for the vendor (ut-g5)\nholder: ws.impl\n")
}

func TestWorkShow_AnItemThatIsNotPausedHasNoPausedLine(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(item("ut-1.2", "The task", "task", "open", "", "ut-1", "project:alpha")), "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	_, stdout, _ := p.run("work", "show", "ut-1.2")

	assert.NotContains(t, stdout, "paused")
}
