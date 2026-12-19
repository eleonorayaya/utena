package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	aDescription = "The need.\nTwo lines."
	anAcceptance = "Done when x.\nAnd y."
)

func TestWorkNew_DescriptionAndAcceptanceGoToBdCreate(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.shim.ReplyFor("create", "ut-p1\n", "", 0)

	code, stdout, stderr := p.run("work", "new", "-p", "alpha", "A goal", "--description", aDescription, "--acceptance", anAcceptance)

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-p1\n", stdout)
	assert.Equal(t, [][]string{p.call("owner", "create", "--title=A goal", "-t", "epic", "-l", "project:alpha,utena:approver:owner", "--silent", "--description="+aDescription, "--acceptance="+anAcceptance, "--id=ut-1")}, p.args())
}

func TestWorkNew_ATaskTakesOnlyAnAcceptance(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(goalJSON("ut-p1", "project:alpha")), "", 0)
	p.shim.ReplyFor("create", "ut-p1.7\n", "", 0)

	code, _, stderr := p.run("work", "new", "T", "--parent", "ut-p1", "--acceptance", anAcceptance)

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, p.call("owner", "create", "--title=T", "-t", "task", "--parent", "ut-p1", "-l", "project:alpha,utena:approver:owner", "--silent", "--acceptance="+anAcceptance), p.args()[1])
}

func TestWorkEdit_SetsTheTextsWithBdUpdate(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(item("ut-1.1", "T", "task", "open", "", "ut-1", "project:alpha")), "", 0)

	code, _, stderr := p.run("work", "edit", "ut-1.1", "--description", aDescription, "--acceptance", anAcceptance)
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, p.writes(), p.call("owner", "update", "ut-1.1", "--description="+aDescription, "--acceptance="+anAcceptance))

	code, _, stderr = p.run("work", "edit", "ut-1.1", "--acceptance", "- starts with a dash")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, p.writes(), p.call("owner", "update", "ut-1.1", "--acceptance=- starts with a dash"))
}

func TestWorkText_BadTextsExit2WithNoCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"new, empty first line":    {"work", "new", "-p", "alpha", "G", "--description", "\nbody"},
		"new, blank":               {"work", "new", "-p", "alpha", "G", "--acceptance", "  "},
		"new, too long":            {"work", "new", "-p", "alpha", "G", "--description", strings.Repeat("x", 8001)},
		"new, a control character": {"work", "new", "-p", "alpha", "G", "--description", "a\x07b"},
		"edit, empty first line":   {"work", "edit", "ut-1.1", "--description", "\nbody"},
		"edit, too long":           {"work", "edit", "ut-1.1", "--acceptance", strings.Repeat("x", 8001)},
		"edit, an empty text":      {"work", "edit", "ut-1.1", "--description", ""},
		"edit, nothing to change":  {"work", "edit", "ut-1.1"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.add("host-a", "alpha")

			code, stdout, stderr := p.run(args...)

			assert.Equal(t, 2, code, stderr)
			assert.Empty(t, stdout)
			assert.Empty(t, p.args())
		})
	}
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	code, _, _ := p.run("work", "new", "-p", "alpha", "G", "--description", strings.Repeat("x", 8000))
	assert.NotEqual(t, 2, code, "8000 bytes is allowed")
}

const textShown = `[{"id":"ut-1.2","title":"The task","status":"open","issue_type":"task","labels":["project:alpha"],"parent":"ut-1","description":"The need.\nTwo lines.","acceptance_criteria":"Done when x.","notes":"a note"}]`

func TestWorkShow_PrintsTheTextsBeforeTheNotesAndLeavesThemOutWhenAbsent(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", textShown, "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2")

	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "parent: ut-1\ndescription:\n  The need.\n  Two lines.\nacceptance:\n  Done when x.\nnotes:\n  1. a note\n")

	code, stdout, stderr = p.run("work", "show", "ut-1.2", "--json")
	require.Equal(t, 0, code, stderr)
	var out struct {
		Item map[string]any `json:"item"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &out))
	assert.Equal(t, "The need.\nTwo lines.", out.Item["description"])
	assert.Equal(t, "Done when x.", out.Item["acceptance"])

	q := newProjectWorld(t, "host-a")
	q.shim.ReplyFor("show", list(item("ut-1.2", "The task", "task", "open", "", "", "project:alpha")), "", 0)
	q.shim.ReplyFor("children", "[]", "", 0)
	code, stdout, stderr = q.run("work", "show", "ut-1.2")
	require.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "description")
	assert.NotContains(t, stdout, "acceptance")
	code, stdout, _ = q.run("work", "show", "ut-1.2", "--json")
	assert.Equal(t, 0, code)
	assert.NotContains(t, stdout, "description")
}

func TestWorkBrief_ShowsTheTextsOfLinkedItems(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", `[{"id":"ut-1.2","title":"Task","status":"open","issue_type":"task","labels":["project:alpha"],"parent":"ut-1"}]`, "", 0)
	replyShow(p, "ut-1", `{"id":"ut-1","title":"The goal","status":"open","issue_type":"epic","labels":["project:alpha"],"description":"What and why.","acceptance_criteria":"Done when z."}`)

	code, stdout, stderr := p.run("work", "brief", "ut-1.2")

	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "  goal ut-1 (open): The goal\n    description:\n      What and why.\n    acceptance:\n      Done when z.\n")
}
