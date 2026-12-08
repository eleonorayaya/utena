package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArtifact_NewDefaultsTheNameAndTypeAndWorkShowListsIt(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", `[{"id":"ut-1","title":"G","status":"open","issue_type":"epic","labels":["project:alpha"]}]`, "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)
	path := filepath.Join(t.TempDir(), "plan.md")
	require.NoError(t, os.WriteFile(path, []byte("# plan"), 0o600))

	code, stdout, stderr := p.run("artifact", "new", "ut-1", path)
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-1\tplan.md@1\t6\n", stdout)

	code, stdout, stderr = p.run("work", "show", "ut-1")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "artifacts:\n")
	assert.Regexp(t, `plan\.md\s+1\s+6\s+text/markdown\s+owner`, stdout)

	code, stdout, stderr = p.run("artifact", "get", "ut-1", "plan.md@1")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "# plan", stdout)

	out := filepath.Join(t.TempDir(), "copy.md")
	code, _, stderr = p.run("artifact", "get", "ut-1", "plan.md", "--output", out)
	require.Equal(t, 0, code, stderr)
	b, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "# plan", string(b))
	code, _, stderr = p.run("artifact", "get", "ut-1", "plan.md", "--output", out)
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "exists; remove it first")

	code, _, stderr = p.run("artifact", "get", "ut-1", "plan.md", "-o", out, "--force")
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr, "unknown flag: --force")

	code, stdout, stderr = p.run("artifact", "show", "ut-1", "plan.md")
	require.Equal(t, 0, code, stderr)
	assert.True(t, strings.HasPrefix(stdout, "VERSION"), stdout)
}

func TestArtifact_UsageErrorsSendNothing(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	dir := t.TempDir()
	tests := map[string][]string{
		"stdin without a name": {"artifact", "new", "ut-1", "-"},
		"a missing file":       {"artifact", "new", "ut-1", filepath.Join(dir, "nope")},
		"a directory":          {"artifact", "new", "ut-1", dir},
		"a bad id":             {"artifact", "new", "UT 1", dir},
		"a bad version":        {"artifact", "get", "ut-1", "plan.md@0"},
		"the old add":          {"artifact", "add", "ut-1", dir},
		"a bad name":           {"artifact", "rm", "ut-1", "../x"},
	}
	for name, args := range tests {
		code, _, stderr := p.run(args...)
		assert.Equal(t, 2, code, "%s: %s", name, stderr)
	}
	assert.Empty(t, p.shim.Calls())
}

func TestArtifactType_ExtensionThenSniff(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "text/markdown", artifactType("a.MD", nil))
	assert.Equal(t, "image/png", artifactType("shot.png", nil))
	assert.Equal(t, "text/plain; charset=utf-8", artifactType("notes", []byte("hello")))
	assert.Equal(t, "application/octet-stream", artifactType("blob", []byte{0, 1, 2, 3}))
}
