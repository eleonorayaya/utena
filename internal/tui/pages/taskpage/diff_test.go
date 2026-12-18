package taskpage_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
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
	page := common.Page(taskpage.New("t1", &s, &a, &c, tuitest.PlainTheme()))
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 28})
	var cmd tea.Cmd
	a, cmd = a.List("t1")
	a, _ = a.Update(cmd())
	return page
}

func hasDiffKey(page common.Page) bool {
	for _, k := range page.Keys().ShortHelp() {
		if k.Help().Desc == "diff" {
			return true
		}
	}
	return false
}

func TestDOpensTheDiffOfATaskWithDiffArtifacts(t *testing.T) {
	page := withArtifacts(tuitest.Version{Name: "diff-utena", Body: "x", ContentType: diff.ContentType})
	assert.True(t, hasDiffKey(page))
	_, cmd := page.Update(tuitest.Key('d'))
	require.NotNil(t, cmd)
	assert.Equal(t, common.OpenMsg{Route: "diff", ID: "t1"}, cmd())
}

func TestDDoesNothingOnATaskWithoutDiffArtifacts(t *testing.T) {
	page := withArtifacts(tuitest.Version{Name: "plan.md", Body: "x", ContentType: "text/markdown"}, tuitest.Version{Name: "diff-x", Body: "x", ContentType: "text/plain"})
	_, cmd := page.Update(tuitest.Key('d'))
	assert.Nil(t, cmd)
	assert.False(t, hasDiffKey(page))
}
