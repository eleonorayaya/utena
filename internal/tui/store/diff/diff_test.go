package diff_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var at = time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)

func version(name, body string) tuitest.Version {
	return tuitest.Version{Name: name, Body: body, ContentType: diff.ContentType, At: at}
}

func fake() *tuitest.FakeArtifacts {
	return tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {
		version("diff-utena", "# utena-diff\n# repo: utena\n"+gitDiff),
		version("diff-utena", "# utena-diff\n# repo: utena\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n"),
		version("diff-docs", "--- a/d\n+++ b/d\n@@ -1 +1 @@\n-a\n+b\n"),
		{Name: "plan.md", Body: "# plan", ContentType: "text/markdown"},
		{Name: "diff-fake", Body: "not a diff artifact", ContentType: "text/plain"},
	}})
}

func TestIsTakesTheDiffNamedArtifactsOfTheDiffType(t *testing.T) {
	assert.True(t, diff.Is(api.Artifact{Name: "diff-utena", ContentType: diff.ContentType}))
	assert.False(t, diff.Is(api.Artifact{Name: "diff-utena", ContentType: "text/plain"}))
	assert.False(t, diff.Is(api.Artifact{Name: "plan.md", ContentType: diff.ContentType}))
}

func TestFetchReadsTheLatestVersionOfEachRepoDiffAndNothingElse(t *testing.T) {
	f := fake()
	s, cmd := diff.New(f).Fetch("t1")
	assert.True(t, s.Of("t1").Loading)
	s, _ = s.Update(cmd())
	e := s.Of("t1")
	assert.False(t, e.Loading)
	assert.True(t, e.Loaded)
	require.Len(t, e.Repos, 2)
	assert.Equal(t, "docs", e.Repos[0].Name, "by name")
	assert.Equal(t, "utena", e.Repos[1].Name)
	assert.Equal(t, 2, e.Repos[1].Version, "the latest")
	assert.Equal(t, at, e.Repos[1].At)
	require.Len(t, e.Repos[1].Files, 1)
	assert.Equal(t, "x", e.Repos[1].Files[0].Path)
	assert.Equal(t, []string{"list t1", "read t1 diff-docs 1", "read t1 diff-utena 2"}, f.Calls())
}

func TestATaskWithoutDiffArtifactsLoadsWithNoRepos(t *testing.T) {
	f := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: "x"}}})
	s, cmd := diff.New(f).Fetch("t1")
	s, _ = s.Update(cmd())
	assert.True(t, s.Of("t1").Loaded)
	assert.Empty(t, s.Of("t1").Repos)
}

func TestAFailedFetchKeepsTheReposOfTheOneBefore(t *testing.T) {
	f := fake()
	s, cmd := diff.New(f).Fetch("t1")
	s, _ = s.Update(cmd())
	f.ListErr = errors.New("down")
	s, cmd = s.Fetch("t1")
	require.NotNil(t, cmd)
	assert.Len(t, s.Of("t1").Repos, 2, "while it loads")
	s, _ = s.Update(cmd())
	e := s.Of("t1")
	assert.EqualError(t, e.Err, "down")
	assert.Len(t, e.Repos, 2)
}

func TestWithoutAClientTheStoreOnlyAppliesMessages(t *testing.T) {
	s, cmd := diff.New(nil).Fetch("t1")
	assert.Nil(t, cmd)
	s, _ = s.Update(diff.Fetched{Item: "t1", Repos: []diff.Repo{{Name: "r", Files: diff.Parse(gitDiff)}}})
	assert.Len(t, s.Of("t1").Repos[0].Files, 3)
}
