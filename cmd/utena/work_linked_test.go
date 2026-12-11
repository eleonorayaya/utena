package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const linkedShown = `[{"id":"ut-1.2.1","title":"Build it","status":"open","issue_type":"task","labels":["project:alpha"],"parent":"ut-1.2","notes":"own note","dependencies":[{"id":"ut-1.1","dependency_type":"blocks"},{"id":"ut-g1","dependency_type":"blocks"},{"id":"ut-1","dependency_type":"blocks"},{"id":"ut-9","dependency_type":"blocks"}]}]`

func replyShow(p *projectWorld, id, js string) {
	p.shim.ReplyWhen([]string{"show", id, "--json", "--readonly"}, "["+js+"]", "", 0)
}

// linkedWorld is a task with a goal, a parent and four after items: a closed one with a reason, notes and an
// artifact, a gate, the goal again, and one that cannot be read.
func linkedWorld(t *testing.T) *projectWorld {
	t.Helper()
	p := newProjectWorld(t, "host-a")
	closed := `{"id":"ut-1.1","title":"Spec","status":"closed","issue_type":"task","labels":["project:alpha"],"parent":"ut-1","close_reason":"Spec done\nsecond line","notes":"Approved with answers\nsecond note","metadata":{"links":["https://a.example/1"]}}`
	p.shim.ReplyFor("show", "["+closed+"]", "", 0)
	path := filepath.Join(t.TempDir(), "spec.md")
	require.NoError(t, os.WriteFile(path, []byte("# spec"), 0o600))
	code, _, stderr := p.run("artifact", "new", "ut-1.1", path)
	require.Equal(t, 0, code, stderr)
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyFor("show", linkedShown, "", 0)
	replyShow(p, "ut-1.1", closed)
	replyShow(p, "ut-1.2", `{"id":"ut-1.2","title":"Parent","status":"open","issue_type":"task","labels":["project:alpha"],"parent":"ut-1","notes":"parent note"}`)
	replyShow(p, "ut-1", `{"id":"ut-1","title":"The goal","status":"open","issue_type":"epic","labels":["project:alpha"],"notes":"goal note"}`)
	replyShow(p, "ut-g1", aGate)
	p.shim.ReplyWhen([]string{"show", "ut-9", "--json", "--readonly"}, "", "Issue ut-9 not found", 1)
	return p
}

func TestWorkShow_LinkedFollowsTheGoalParentsAndAfterItemsOnce(t *testing.T) {
	t.Parallel()
	p := linkedWorld(t)

	code, stdout, stderr := p.run("work", "show", "ut-1.2.1")

	require.Equal(t, 0, code, stderr)
	_, linked, ok := strings.Cut(stdout, "linked:\n")
	require.True(t, ok, stdout)
	assert.Equal(t, `  goal ut-1 (open): The goal
    notes:
      1. goal note
  parent ut-1.2 (open): Parent
    notes:
      1. parent note
  after ut-1.1 (closed): Spec
    close reason:
      Spec done
      second line
    links:
      https://a.example/1
    notes:
      1. Approved with answers
      2. second note
    artifacts: spec.md@1   utena artifact get ut-1.1 spec.md
  after ut-9
`, linked)
	assert.NotContains(t, stdout, "ut-g1 (")
	assert.Contains(t, stdout, "tags: -\n")
}

func TestWorkShow_BriefCutsEachLinkedItemToAHeaderAndCounts(t *testing.T) {
	t.Parallel()
	p := linkedWorld(t)

	code, stdout, stderr := p.run("work", "show", "ut-1.2.1", "--brief")

	require.Equal(t, 0, code, stderr)
	_, linked, _ := strings.Cut(stdout, "linked:\n")
	assert.Equal(t, `  goal ut-1 (open): The goal
    notes: 1 (utena work show ut-1)
  parent ut-1.2 (open): Parent
    notes: 1 (utena work show ut-1.2)
  after ut-1.1 (closed): Spec
    close reason: Spec done
    notes: 2 (utena work show ut-1.1)
    artifacts: spec.md
  after ut-9
`, linked)
}

func TestWorkShow_LinkedJSONAddsTheArrayAndBriefDropsNotesAndLinks(t *testing.T) {
	t.Parallel()
	p := linkedWorld(t)
	type out struct {
		Item   map[string]any `json:"item"`
		Linked []struct {
			Relation   string         `json:"relation"`
			Item       map[string]any `json:"item"`
			Notes      int            `json:"notes"`
			Artifacts  []any          `json:"artifacts"`
			Unreadable bool           `json:"unreadable"`
		} `json:"linked"`
		WaitingOn []any `json:"waiting_on"`
	}

	code, stdout, stderr := p.run("work", "show", "ut-1.2.1", "--json")
	require.Equal(t, 0, code, stderr)
	var full out
	require.NoError(t, json.Unmarshal([]byte(stdout), &full))
	require.Len(t, full.Linked, 4)
	assert.Equal(t, "goal", full.Linked[0].Relation)
	assert.Equal(t, "parent", full.Linked[1].Relation)
	assert.Equal(t, "after", full.Linked[2].Relation)
	assert.Equal(t, "ut-1.1", full.Linked[2].Item["id"])
	assert.Equal(t, "Approved with answers\nsecond note", full.Linked[2].Item["notes"])
	assert.Len(t, full.Linked[2].Artifacts, 1)
	assert.True(t, full.Linked[3].Unreadable)
	assert.Equal(t, "ut-9", full.Linked[3].Item["id"])

	code, stdout, stderr = p.run("work", "show", "ut-1.2.1", "--json", "--brief")
	require.Equal(t, 0, code, stderr)
	var brief out
	require.NoError(t, json.Unmarshal([]byte(stdout), &brief))
	require.Len(t, brief.Linked, 4)
	assert.NotContains(t, brief.Linked[2].Item, "notes")
	assert.NotContains(t, brief.Linked[2].Item, "links")
	assert.Equal(t, 2, brief.Linked[2].Notes)
	assert.Equal(t, "own note", brief.Item["notes"])
}

func TestWorkShow_LinkedIsAnEmptyArrayInJSONWhenThereIsNothingToFollow(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(goalJSON("ut-1", "project:alpha")), "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1", "--json")

	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, `"linked":[]`)
	_, text, _ := p.run("work", "show", "ut-1")
	assert.NotContains(t, text, "linked:")
}

func TestWorkShow_LinkedStopsAtTwelveAndNamesTheRest(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	deps := ""
	for i := 1; i <= 14; i++ {
		deps += fmt.Sprintf(`,{"id":"ut-1.%d","dependency_type":"blocks"}`, i)
		replyShow(p, fmt.Sprintf("ut-1.%d", i), fmt.Sprintf(`{"id":"ut-1.%d","title":"T%d","status":"closed","issue_type":"task","labels":["project:alpha"],"parent":"ut-1"}`, i, i))
	}
	p.shim.ReplyFor("show", `[{"id":"ut-1.20","title":"Last","status":"open","issue_type":"task","labels":["project:alpha"],"parent":"ut-1","dependencies":[`+deps[1:]+`]}]`, "", 0)
	replyShow(p, "ut-1", `{"id":"ut-1","title":"G","status":"open","issue_type":"epic","labels":["project:alpha"]}`)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.20")

	require.Equal(t, 0, code, stderr)
	assert.Equal(t, 12, strings.Count(stdout, "\n  goal ")+strings.Count(stdout, "\n  after "))
	assert.Contains(t, stdout, "  after ut-1.11 (closed): T11\n")
	assert.NotContains(t, stdout, "T12")
	assert.Contains(t, stdout, "  3 more: utena work show ut-1.12; utena work show ut-1.13; utena work show ut-1.14\n")
}

func TestWorkShow_WithoutTheLinkedParameterTheReplyIsAsBefore(t *testing.T) {
	t.Parallel()
	p := linkedWorld(t)

	plain, err := p.client.ShowWork(context.Background(), "ut-1.2.1")
	require.NoError(t, err)
	assert.Empty(t, plain.Linked)
	assert.Empty(t, plain.LinkedMore)

	_, err = p.client.ShowWorkLinked(context.Background(), "ut-1.2.1", "everything")
	assert.Error(t, err)
}
