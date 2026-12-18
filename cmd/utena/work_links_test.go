package main

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const linkedShow = `[{"id":"ut-1.2","title":"The task","status":"open","issue_type":"task","labels":["project:alpha"],"metadata":{"links":["https://a.example/1","https://a.example/2"]}}]`

func TestWorkNew_LinksGoIntoTheCreateMetadata(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.add("host-a", "alpha")
	p.shim.ReplyFor("create", "ut-p1\n", "", 0)

	code, stdout, stderr := p.run("work", "new", "-p", "alpha", "A goal", "--link", "https://a.example/1", "--link", "https://a.example/2")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-p1\n", stdout)
	assert.Equal(t, [][]string{p.call("owner", "create", "--title=A goal", "-t", "epic", "-l", "project:alpha,utena:approver:owner", "--silent", "--metadata", `{"links":["https://a.example/1","https://a.example/2"]}`, "--id=ut-1")}, p.args())
}

func TestWorkNew_ATaskTakesLinksToo(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(goalJSON("ut-p1", "project:alpha")), "", 0)
	p.shim.ReplyFor("create", "ut-p1.7\n", "", 0)

	code, _, stderr := p.run("work", "new", "T", "--parent", "ut-p1", "--link", "https://a.example/pr/7")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, p.call("owner", "create", "--title=T", "-t", "task", "--parent", "ut-p1", "-l", "project:alpha,utena:approver:owner", "--silent", "--metadata", `{"links":["https://a.example/pr/7"]}`), p.args()[1])
}

func TestWorkLinks_BadLinksAndEmptyEditsExit2WithNoCall(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"new with a bad link":    {"work", "new", "-p", "alpha", "G", "--link", "ftp://a.example"},
		"new with a space":       {"work", "new", "-p", "alpha", "G", "--link", "https://a.example/a b"},
		"edit with a bad link":   {"work", "edit", "ut-1.1", "--link", "nope"},
		"edit with a bad remove": {"work", "edit", "ut-1.1", "--no-link", "nope"},
		"edit with no flag":      {"work", "edit", "ut-1.1"},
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
}

func TestWorkLinks_MoreThanTwentyOnTheCommandLineExit2(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	args := []string{"work", "edit", "ut-1.1"}
	for i := 0; i < 21; i++ {
		args = append(args, "--link", "https://a.example/"+string(rune('a'+i)))
	}

	code, _, stderr := p.run(args...)

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "at most 20")
	assert.Empty(t, p.args())
}

func TestWorkEdit_LinkAndNoLinkMakeOneUpdateWithTheWholeArray(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", linkedShow, "", 0)

	code, stdout, stderr := p.run("work", "edit", "ut-1.2", "--link", "https://a.example/3", "--no-link", "https://a.example/1", "--no-link", "https://a.example/none")

	assert.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout)
	assert.Equal(t, [][]string{
		p.call("owner", "show", "ut-1.2", "--json", "--readonly"),
		p.call("owner", "update", "ut-1.2", "--metadata", `{"links":["https://a.example/2","https://a.example/3"]}`),
	}, p.args())
}

func TestWorkEdit_AnUnknownItemForLinksExits3(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", "", "Issue ut-9 not found", 1)

	code, _, stderr := p.run("work", "edit", "ut-9", "--link", "https://a.example/1")

	assert.Equal(t, 3, code, stderr)
}

func TestWorkShow_LinksPrintAfterTheTagsAndAreLeftOutWhenThereAreNone(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", linkedShow, "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "tags: -\nlinks:\n  https://a.example/1\n  https://a.example/2\n")

	q := newProjectWorld(t, "host-a")
	q.shim.ReplyFor("show", list(item("ut-1.2", "The task", "task", "open", "", "ut-1", "project:alpha")), "", 0)
	q.shim.ReplyFor("children", "[]", "", 0)
	code, stdout, stderr = q.run("work", "show", "ut-1.2")
	assert.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "links:")
}

func TestWorkShow_LinksAreInTheJSONOnlyWhenThereAreSome(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", linkedShow, "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2", "--json")

	require.Equal(t, 0, code, stderr)
	var out struct {
		Item map[string]any `json:"item"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &out))
	assert.Equal(t, []any{"https://a.example/1", "https://a.example/2"}, out.Item["links"])

	q := newProjectWorld(t, "host-a")
	q.shim.ReplyFor("show", list(item("ut-1.2", "The task", "task", "open", "", "ut-1", "project:alpha")), "", 0)
	q.shim.ReplyFor("children", "[]", "", 0)
	code, stdout, stderr = q.run("work", "show", "ut-1.2", "--json")
	require.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "links")
}

func TestWorkShow_AControlCharacterInALinkNeverReachesTheScreen(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", `[{"id":"ut-1.2","title":"T","status":"open","issue_type":"task","labels":["project:alpha"],"metadata":{"links":["https://a.example/\u001b[2Jx"]}}]`, "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)

	code, stdout, stderr := p.run("work", "show", "ut-1.2")

	assert.Equal(t, 0, code, stderr)
	assert.NotContains(t, stdout, "\x1b")
	assert.Contains(t, stdout, "  https://a.example/[2Jx\n")
}
