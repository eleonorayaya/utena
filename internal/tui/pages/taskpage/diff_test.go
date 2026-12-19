package taskpage_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func withArtifacts(vs ...tuitest.Version) common.Page {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "t1", Type: "task", Status: "open"}}}})
	a := artifacts.New(tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": vs}))
	c := comments.New(nil)
	page := common.Page(taskpage.New("t1", &s, &a, &c, &diff.Store{}, tuitest.PlainTheme()))
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 28})
	var cmd tea.Cmd
	a, cmd = a.List("t1")
	listed := cmd()
	a, _ = a.Update(listed)
	page, _ = page.Update(listed)
	return page
}

func trimLines(s string) string {
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(ls, "\n")
}

func hasDiffKey(page common.Page) bool {
	for _, k := range page.Keys().ShortHelp() {
		if k.Help().Desc == "diff" {
			return true
		}
	}
	return false
}

func TestDOpensTheDiffInTheSidePanelOfATaskWithDiffArtifacts(t *testing.T) {
	page := withArtifacts(tuitest.Version{Name: "diff-utena", Body: "x", ContentType: diff.ContentType})
	assert.True(t, hasDiffKey(page))
	_, cmd := page.Update(tuitest.Key('d'))
	require.NotNil(t, cmd)
	msg, ok := cmd().(common.ShowPanelMsg)
	require.True(t, ok)
	assert.Equal(t, "Diff t1", msg.Page.Title())
}

func TestTheDiffArtifactsAreNotListedAndOneDiffRowOpensTheDiffInThePanel(t *testing.T) {
	page := withArtifacts(tuitest.Version{Name: "plan.md", Body: "x", ContentType: "text/markdown"}, tuitest.Version{Name: "diff-utena", Body: "x", ContentType: diff.ContentType}, tuitest.Version{Name: "diff-rex", Body: "x", ContentType: diff.ContentType})
	got := trimLines(ansi.Strip(page.View()))
	assert.NotContains(t, got, "diff-utena")
	assert.NotContains(t, got, "diff-rex")
	assert.Contains(t, got, "plan.md")
	assert.Regexp(t, "(?m)^Diff$", got)
	assert.Regexp(t, "(?m)^  Diff", got) // the row, until the diff is loaded
	assert.Less(t, strings.Index(got, "Attachments"), strings.Index(got, "plan.md"))
	assert.Less(t, strings.Index(got, "plan.md"), strings.Index(got, "\nDiff\n"))
	page, _ = page.Update(tuitest.Key('j'))
	assert.Regexp(t, "(?m)^▸ Diff", ansi.Strip(page.View()))
	_, cmd := page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	msg, ok := cmd().(common.ShowPanelMsg)
	require.True(t, ok)
	assert.Equal(t, "Diff t1", msg.Page.Title())
}

func TestTheDiffRowShowsTheLinesAddedAndRemoved(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "t1", Type: "task", Status: "open"}}}})
	a := artifacts.New(tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "diff-utena", Body: "x", ContentType: diff.ContentType}}}))
	d := diff.New(nil)
	d, _ = d.Update(diff.Fetched{Item: "t1", Repos: []diff.Repo{{Name: "utena", Files: diff.Parse("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,2 +1,3 @@\n a\n-b\n+c\n+d\n")}}})
	page := common.Page(taskpage.New("t1", &s, &a, &comments.Store{}, &d, tuitest.PlainTheme()))
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 28})
	var cmd tea.Cmd
	a, cmd = a.List("t1")
	listed := cmd()
	a, _ = a.Update(listed)
	page, _ = page.Update(listed)
	got := trimLines(ansi.Strip(page.View()))
	assert.Contains(t, got, "+2 −1 · 1 file")
	assert.NotContains(t, got, "Attachments")
	assert.Regexp(t, "(?m)^Diff$", got)
}

func TestDDoesNothingOnATaskWithoutDiffArtifacts(t *testing.T) {
	page := withArtifacts(tuitest.Version{Name: "plan.md", Body: "x", ContentType: "text/markdown"}, tuitest.Version{Name: "diff-x", Body: "x", ContentType: "text/plain"})
	_, cmd := page.Update(tuitest.Key('d'))
	assert.Nil(t, cmd)
	assert.False(t, hasDiffKey(page))
}
