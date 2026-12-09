package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkLs_StateClosedListsOnlyClosedItemsAsATable(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(item("ut-1.1", "Open one", "task", "open", "", "ut-1", "project:alpha"), item("ut-1.2", "Done one", "task", "closed", "", "ut-1", "project:alpha")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--state", "closed")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stderr)
	assert.Equal(t, "ID      TYPE  STATUS  HOLDER  PROJECT  TITLE\nut-1.2  task  closed  -       alpha    Done one\n", stdout)
	assert.Equal(t, [][]string{p.call("owner", "list", "--json", "--limit", "100", "--all", "--readonly")}, p.args())
}

func TestWorkLs_StateOpenIsTheDefaultTree(t *testing.T) {
	t.Parallel()
	var outs [2]string
	for i, args := range [][]string{{"work", "ls"}, {"work", "ls", "--state", "open"}} {
		p := newProjectWorld(t, "host-a")
		p.shim.ReplyFor("list", list(item("ut-1", "Goal", "epic", "open", "", "", "project:alpha")), "", 0)
		code, stdout, stderr := p.run(args...)
		require.Equal(t, 0, code, stderr)
		assert.Empty(t, stderr)
		outs[i] = stdout
	}
	assert.Equal(t, outs[0], outs[1])
}

func TestWorkLs_CreatorLimitsTheItemsAsATable(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(createdBy(task("ut-1.1", "open"), "ws.impl"), createdBy(task("ut-1.2", "open"), "owner")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--creator", "ws.impl")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "ut-1.1")
	assert.NotContains(t, stdout, "ut-1.2")
	assert.Contains(t, stdout, "ID ")
}

func TestWorkLs_CreatorGoesWithState(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("ready", list(createdBy(task("ut-1.1", "open"), "ws.impl"), createdBy(task("ut-1.2", "open"), "owner")), "", 0)

	code, stdout, stderr := p.run("work", "ls", "--state", "ready", "--creator", "me")

	assert.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "ut-1.1")
	assert.Contains(t, stdout, "ut-1.2")
}

func TestWork_StateAndCreatorRefusals(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args []string
		want string
	}{
		"ls unknown state":       {[]string{"work", "ls", "--state", "bogus"}, "must be one of open, ready, blocked, closed, done, all"},
		"ls empty state":         {[]string{"work", "ls", "--state", ""}, "must be one of"},
		"ls empty creator":       {[]string{"work", "ls", "--creator", ""}, "--creator needs a NAME"},
		"ls state with --ready":  {[]string{"work", "ls", "--state", "ready", "--ready"}, "--ready is now --state ready: give only --state"},
		"ls state with --all":    {[]string{"work", "ls", "--state", "open", "--all"}, "--all is now --state all: give only --state"},
		"ls blocked and mine":    {[]string{"work", "ls", "--state", "blocked", "--mine"}, "exclude each other"},
		"ls closed and mine":     {[]string{"work", "ls", "--state", "closed", "--mine"}, "exclude each other"},
		"watch all":              {[]string{"work", "watch", "--state", "all"}, "must be one of open, ready, blocked, closed, done"},
		"watch state and closed": {[]string{"work", "watch", "--state", "open", "--closed"}, "--closed is now --state closed: give only --state"},
		"watch empty creator":    {[]string{"work", "watch", "--creator", ""}, "--creator needs a NAME"},
		"sign-off with state":    {[]string{"work", "ls", "--sign-off", "--state", "open"}, "--sign-off does not go with --state"},
		"sign-off with creator":  {[]string{"work", "ls", "--sign-off", "--creator", "me"}, "--sign-off does not go with --creator"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")

			code, stdout, stderr := p.run(tc.args...)

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tc.want)
			assert.Empty(t, p.args())
		})
	}
}

func TestWorkLs_TheOldStateFlagsStillWorkAndWarnOnce(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		flag, state string
		reply       string
		call        []string
	}{
		"ready":   {"--ready", "ready", "ready", []string{"ready", "--json", "--limit", "100", "-t", "task", "--readonly"}},
		"blocked": {"--blocked", "blocked", "blocked", []string{"blocked", "--json", "--readonly"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor(tc.reply, "[]", "", 0)
			p.shim.ReplyFor("blocked", "[]", "", 0)

			code, _, stderr := p.run("work", "ls", tc.flag)

			assert.Equal(t, 0, code, stderr)
			assert.Equal(t, "utena: "+tc.flag+" is now --state "+tc.state+"\n", stderr)
			assert.Equal(t, [][]string{p.call("owner", tc.call...)}, p.args())
		})
	}

	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(item("ut-1", "Goal", "epic", "open", "", "", "project:alpha")), "", 0)
	code, _, stderr := p.run("work", "ls", "--all")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "utena: --all is now --state all\n", stderr)
	assert.Equal(t, [][]string{p.call("owner", "list", "--json", "--limit", "100", "--all", "--readonly")}, p.args())
}

func TestWorkWatch_TheOldStateFlagsStillWorkAndWarnOnce(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(readyList, list(task("ut-1.1", "open")), "", 0)
	code, stdout, stderr := p.run("work", "watch", "--ready", "--once")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, taskCells("ut-1.1", "open"), stdout)
	assert.Equal(t, "utena: --ready is now --state ready\n", stderr)

	p = newProjectWorld(t, "host-a")
	w := p.watch("--closed")
	w.afterMorePolls()
	assert.Equal(t, 5, w.stop())
	assert.True(t, strings.HasPrefix(w.stderr.String(), "utena: --closed is now --state closed\n"), w.stderr.String())
}

func TestWorkLsAndWatch_TheOldStateFlagsAreHiddenFromHelp(t *testing.T) {
	t.Parallel()
	for _, sub := range []string{"ls", "watch"} {
		code, stdout, stderr := runWithEnv(t, envWith(t, nil), "work", sub, "--help")
		require.Equal(t, 0, code, stderr)
		assert.Contains(t, stdout, "--state", sub)
		assert.Contains(t, stdout, "--creator", sub)
		for _, old := range []string{"--ready", "--blocked", "--closed", "--all"} {
			assert.NotContains(t, stdout, old, sub)
		}
	}
}
