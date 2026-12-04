package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func showTask(p *projectWorld, typ string) {
	p.shim.ReplyFor("show", list(item("ut-1.1", "A task", typ, "open", "", "ut-1", "project:alpha")), "", 0)
}

func TestWorkEdit_RunsRemovesThenAddsThenTheTitle(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	showTask(p, "task")

	code, stdout, stderr := p.run("work", "edit", "ut-1.1", "--title", "New name", "--after", "ut-1.2", "--after", "ut-1.3", "--no-after", "ut-1.4", "--no-after", "ut-1.5")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "dep", "rm", "ut-1.1", "ut-1.4"),
		p.call("owner", "dep", "rm", "ut-1.1", "ut-1.5"),
		p.call("owner", "show", "ut-1.1", "--json", "--readonly"),
		p.call("owner", "dep", "add", "ut-1.1", "ut-1.2"),
		p.call("owner", "dep", "add", "ut-1.1", "ut-1.3"),
		p.call("owner", "update", "ut-1.1", "--title=New name"),
	}, p.args())
}

func TestWorkEdit_OneFlagMakesOnlyItsCalls(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args []string
		want [][]string
	}{
		"a title":               {[]string{"--title", "New"}, [][]string{{"update", "ut-1.1", "--title=New"}}},
		"a title with a dash":   {[]string{"--title=-x leading"}, [][]string{{"update", "ut-1.1", "--title=-x leading"}}},
		"stop waiting":          {[]string{"--no-after", "ut-9"}, [][]string{{"dep", "rm", "ut-1.1", "ut-9"}}},
		"start waiting":         {[]string{"--after", "ut-9"}, [][]string{{"show", "ut-1.1", "--json", "--readonly"}, {"dep", "add", "ut-1.1", "ut-9"}}},
		"a removal and a title": {[]string{"--no-after", "ut-9", "--title", "T"}, [][]string{{"dep", "rm", "ut-1.1", "ut-9"}, {"update", "ut-1.1", "--title=T"}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			showTask(p, "task")

			code, stdout, stderr := p.run(append([]string{"work", "edit", "ut-1.1"}, tc.args...)...)

			assert.Equal(t, 0, code, stderr)
			assert.Empty(t, stdout)
			var want [][]string
			for _, c := range tc.want {
				want = append(want, p.call("owner", c...))
			}
			assert.Equal(t, want, p.args())
		})
	}
}

func TestWorkEdit_AnAgentCallerActsAsItself(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.withAgent("ws", "impl")

	code, _, stderr := p.run("work", "edit", "ut-1.1", "--title", "New", "-w", "ws", "--as", "impl")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, [][]string{p.call("ws.impl", "update", "ut-1.1", "--title=New")}, p.args())
}

func TestWorkEdit_UsageErrorsMakeNoBdCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"no flag":                {"work", "edit", "ut-1.1"},
		"no ID":                  {"work", "edit", "--title", "T"},
		"two IDs":                {"work", "edit", "ut-1.1", "ut-1.2", "--title", "T"},
		"a bad ID":               {"work", "edit", "bad id", "--title", "T"},
		"an empty title":         {"work", "edit", "ut-1.1", "--title", ""},
		"a title with a newline": {"work", "edit", "ut-1.1", "--title", "a\nb"},
		"a bad after":            {"work", "edit", "ut-1.1", "--after", "bad id"},
		"a bad no-after":         {"work", "edit", "ut-1.1", "--no-after", "-x"},
		"one good, one bad":      {"work", "edit", "ut-1.1", "--title", "T", "--after", "ut-2", "--after", "-x"},
		"a bad caller":           {"work", "edit", "ut-1.1", "--title", "T", "-w", "ws"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, _ := p.run(args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Empty(t, p.args())
		})
	}
}

func TestWorkEdit_AfterOnAPieceIsRefusedBeforeAnyChange(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	showTask(p, "epic")

	code, stdout, stderr := p.run("work", "edit", "ut-1.1", "--after", "ut-2", "--title", "T")

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "after goes with a task")
	assert.Equal(t, [][]string{p.call("owner", "show", "ut-1.1", "--json", "--readonly")}, p.args())
}

func TestWorkEdit_BdAnswers(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args   []string
		stderr string
		code   int
		msg    string
	}{
		"a cycle":               {[]string{"--after", "ut-2"}, "Error: adding dependency would create a cycle", 1, "would create a cycle"},
		"itself":                {[]string{"--after", "ut-1.1"}, "Error: cannot add self-dependency: ut-1.1 cannot depend on itself", 1, "self-dependency"},
		"an unknown dependency": {[]string{"--after", "ut-nope"}, "Error: resolving dependency ID ut-nope: resolving issue ID ut-nope: no issue found matching \"ut-nope\"", 3, "no issue found"},
		"an unknown item":       {[]string{"--title", "T"}, "Error: resolving issue ID ut-1.1: no issue found matching \"ut-1.1\"", 3, "no issue found"},
		"another bd failure":    {[]string{"--title", "T"}, "dolt exploded", 1, "dolt exploded"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			showTask(p, "task")
			p.shim.ReplyFor("dep", "", tc.stderr, 1)
			p.shim.ReplyFor("update", "", tc.stderr, 1)

			code, stdout, stderr := p.run(append([]string{"work", "edit", "ut-1.1"}, tc.args...)...)

			assert.Equal(t, tc.code, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "utena: work edit: ")
			assert.Contains(t, stderr, tc.msg)
		})
	}
}

func TestWorkEdit_AFailedRemoveStopsBeforeTheAddsAndTheTitle(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("dep", "", "dolt exploded", 1)

	code, _, _ := p.run("work", "edit", "ut-1.1", "--no-after", "ut-9", "--after", "ut-2", "--title", "T")

	assert.Equal(t, 1, code)
	assert.Equal(t, [][]string{p.call("owner", "dep", "rm", "ut-1.1", "ut-9")}, p.args())
}
