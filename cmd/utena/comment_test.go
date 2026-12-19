package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func commentWorld(t *testing.T, labels string) (*projectWorld, string) {
	t.Helper()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", `[{"id":"ut-1","title":"T","status":"in_progress","issue_type":"task","assignee":"ws.impl","labels":["project:alpha"`+labels+`]}]`, "", 0)
	dir := t.TempDir()
	path := filepath.Join(dir, "plan.md")
	require.NoError(t, os.WriteFile(path, []byte("one\ntwo\nthree\nfour\n"), 0o600))
	code, _, stderr := p.run("artifact", "new", "ut-1", path)
	require.Equal(t, 0, code, stderr)
	return p, dir
}

func TestComment_ReviewReplyAndResolveWithANewVersion(t *testing.T) {
	t.Parallel()
	p, dir := commentWorld(t, "")
	p.withAgent("ws", "impl")

	code, stdout, stderr := p.run("comment", "add", "ut-1", "plan.md", "--lines", "2-3", "why two and three?")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "1\n", stdout)
	code, stdout, _ = p.run("comment", "add", "ut-1", "plan.md@1", "--lines", "4", "typo")
	require.Equal(t, 0, code)
	assert.Equal(t, "2\n", stdout)

	code, stdout, _ = p.run("comment", "ls", "ut-1")
	require.Equal(t, 0, code)
	assert.Empty(t, stdout, "drafts are not in the open list")
	code, stdout, _ = p.run("comment", "ls", "ut-1", "--all")
	require.Equal(t, 0, code)
	assert.Contains(t, stdout, "1\tplan.md@1\t2-3\towner\twhy two and three?\t(draft)")

	code, stdout, stderr = p.run("comment", "send", "ut-1")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "review 1\t2 comments\n", stdout)

	code, stdout, stderr = p.runAs("ws", "impl", "comment", "reply", "ut-1", "1", "because")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "3\n", stdout)
	code, stdout, _ = p.runAs("ws", "impl", "comment", "ls", "ut-1")
	require.Equal(t, 0, code)
	assert.Contains(t, stdout, "1\tplan.md@1\t2-3\towner\twhy two and three?\n  3\tws.impl\tbecause\n")
	assert.Contains(t, stdout, "2\tplan.md@1\t4\t")

	next := filepath.Join(dir, "plan.md")
	require.NoError(t, os.WriteFile(next, []byte("zero\none\ntwo\nthree\nfour\n"), 0o600))
	code, stdout, stderr = p.runAs("ws", "impl", "artifact", "new", "ut-1", next, "--resolve", "1")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "ut-1\tplan.md@2\t")
	assert.Contains(t, stdout, "resolved comment 1 in v2\n")

	code, stdout, _ = p.run("comment", "ls", "ut-1")
	require.Equal(t, 0, code)
	assert.Equal(t, "2\tplan.md@2\t5\towner\ttypo\n", stdout, "the open one moved down a line")
	code, stdout, _ = p.run("comment", "ls", "ut-1", "--all")
	require.Equal(t, 0, code)
	assert.Contains(t, stdout, "resolved in v2")

	code, _, stderr = p.run("comment", "reopen", "ut-1", "1")
	require.Equal(t, 0, code, stderr)
	code, _, stderr = p.run("comment", "reopen", "ut-1", "1")
	assert.Equal(t, 1, code, "not resolved: refused")
	assert.Contains(t, stderr, "not resolved")
	code, stdout, _ = p.runAs("ws", "impl", "comment", "resolve", "ut-1", "1")
	require.Equal(t, 0, code)
	assert.Equal(t, "1\tresolved in v2\n", stdout)

	code, stdout, _ = p.run("comment", "ls", "ut-1", "--json")
	require.Equal(t, 0, code)
	assert.Contains(t, stdout, `"comments":[`)
}

func TestComment_SendBackIsWorkSendBack(t *testing.T) {
	t.Parallel()
	p, _ := commentWorld(t, `,"utena:done","utena:approver:owner"`)
	code, _, stderr := p.run("comment", "add", "ut-1", "plan.md", "--lines", "1", "fix")
	require.Equal(t, 0, code, stderr)

	code, _, stderr = p.run("comment", "send", "ut-1", "--send-back")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "--send-back needs TEXT")

	code, stdout, stderr := p.run("comment", "send", "ut-1", "needs work", "--send-back")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "review 1\t1 comments\tsent back\n", stdout)
}

func TestComment_UsageErrorsSendNothing(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	tests := map[string][]string{
		"no lines":        {"comment", "add", "ut-1", "plan.md", "text"},
		"bad lines":       {"comment", "add", "ut-1", "plan.md", "--lines", "3-1", "text"},
		"line zero":       {"comment", "add", "ut-1", "plan.md", "--lines", "0", "text"},
		"empty text":      {"comment", "add", "ut-1", "plan.md", "--lines", "1", " "},
		"bad version":     {"comment", "add", "ut-1", "plan.md@0", "--lines", "1", "text"},
		"bad number":      {"comment", "reply", "ut-1", "x", "text"},
		"empty reply":     {"comment", "reply", "ut-1", "1", ""},
		"bad id":          {"comment", "ls", "UT 1"},
		"send-back text":  {"comment", "send", "ut-1", "--send-back"},
		"bad resolve":     {"artifact", "new", "ut-1", "x", "--resolve", "a"},
		"resolve rm text": {"comment", "rm", "ut-1", "1", "extra"},
	}
	for name, args := range tests {
		code, _, stderr := p.run(args...)
		assert.Equal(t, 2, code, "%s: %s", name, stderr)
	}
	assert.Empty(t, p.shim.Calls())
}

func TestComment_RmDeletesADraftAndIsMarkedDestructive(t *testing.T) {
	t.Parallel()
	p, _ := commentWorld(t, "")
	_, _, _ = p.run("comment", "add", "ut-1", "plan.md", "--lines", "1", "oops")

	code, _, stderr := p.run("comment", "rm", "ut-1", "1")
	require.Equal(t, 0, code, stderr)
	code, stdout, _ := p.run("comment", "ls", "ut-1", "--all")
	require.Equal(t, 0, code)
	assert.Empty(t, stdout)
	code, _, _ = p.run("comment", "rm", "ut-1", "1")
	assert.Equal(t, 3, code, "gone")
}
