package taskpage_test

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/readerpage"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func withAttachments(t *testing.T) (common.Page, *tuitest.FakeArtifacts) {
	f := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t2": {{Name: "plan.md", Body: "# One"}, {Name: "plan.md", Body: "# Two"}, {Name: "notes.txt", Body: "hi"}}})
	a := artifacts.New(f)
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	page := common.Page(taskpage.New("t2", &s, &a, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()))
	cmd := page.Init()
	require.NotNil(t, cmd)
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 60})
	req, ok := cmd().(artifacts.ListMsg)
	require.True(t, ok)
	assert.Equal(t, "t2", req.Item)
	a, call := a.List(req.Item)
	listed := call()
	a, _ = a.Update(listed)
	page, _ = page.Update(listed)
	return page, f
}

func TestTheTaskListsItsAttachmentsAboveItsDescription(t *testing.T) {
	page, f := withAttachments(t)
	assert.Equal(t, []string{"list t2"}, f.Calls())
	got := ansi.Strip(page.View())
	assert.Regexp(t, "(?s)Attachments *\n▸ plan.md +v2 of 2.*\n  notes.txt.*Description", got)
}

func TestEnterOpensTheSelectedAttachmentInTheReader(t *testing.T) {
	page, _ := withAttachments(t)
	page, _ = page.Update(tuitest.Key('j'))
	_, cmd := page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	show, ok := cmd().(common.ShowPanelMsg)
	require.True(t, ok)
	r, ok := show.Page.(*readerpage.Page)
	require.True(t, ok)
	assert.Equal(t, "First goal › Test it › notes.txt", r.Title(), "the breadcrumb of the task, then the file")
}

func TestWithoutAttachmentsEnterDoesNothing(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	a := artifacts.New(nil)
	page := common.Page(taskpage.New("t2", &s, &a, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()))
	_, cmd := page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, cmd)
}

func TestTheSelectedAttachmentStaysInViewWhenMovingDownAndUp(t *testing.T) {
	var vs []tuitest.Version
	for i := range 30 {
		vs = append(vs, tuitest.Version{Name: fmt.Sprintf("file-%02d.md", i), Body: "x"})
	}
	f := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t2": vs})
	a := artifacts.New(f)
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	page := common.Page(taskpage.New("t2", &s, &a, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()))
	page, _ = page.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	a, call := a.List("t2")
	listed := call()
	a, _ = a.Update(listed)
	page, _ = page.Update(listed)
	for range 20 {
		page, _ = page.Update(tuitest.Key('j'))
	}
	assert.Regexp(t, "(?m)^▸ file-20.md", ansi.Strip(page.View()))
	for range 20 {
		page, _ = page.Update(tuitest.Key('k'))
	}
	assert.Regexp(t, "(?m)^▸ file-00.md", ansi.Strip(page.View()))
}
