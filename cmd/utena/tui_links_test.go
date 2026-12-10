package main

import (
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

const tuiPRNote = "Review and merge: https://github.com/example/repo/pull/7."

// setTaskLink gives the task ut-p3.1, a task awaiting approval in the fixture, the one link.
func setTaskLink(f *tuiFake, link string) { taskLink(&f.list, link) }

// editTask applies mod to the task id wherever the list holds it.
func editTask(list *api.WorkListResponse, id string, mod func(*api.WorkItem)) {
	for _, items := range [][]api.WorkItem{list.Items, list.ToApprove} {
		for i := range items {
			if items[i].ID == id {
				mod(&items[i])
			}
		}
	}
}

// dropTask removes the task id from the list.
func dropTask(list *api.WorkListResponse, id string) {
	gone := func(it api.WorkItem) bool { return it.ID == id }
	list.Items = slices.DeleteFunc(slices.Clone(list.Items), gone)
	list.ToApprove = slices.DeleteFunc(slices.Clone(list.ToApprove), gone)
}

func taskLink(list *api.WorkListResponse, link string) {
	for _, items := range [][]api.WorkItem{list.Items, list.ToApprove} {
		for i := range items {
			if items[i].ID == "ut-p3.1" {
				items[i].Links = []string{link}
			}
		}
	}
}

func linkFake(notes string) *tuiFake {
	f := docFake(tuiDocSample)
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: notes}}, nil
	}
	return f
}

func openBlockedTask(t *testing.T, f *tuiFake, w, h int) *tuiModel {
	t.Helper()
	m := newTestModel(f, tuiOptions{}, w, h)
	settle(m, m.openItem(slicesIndexWait(m.visWaits(), "ut-p4.1"), screenNow))
	require.Equal(t, "ut-p4.1", m.item.wait.id)
	return m
}

func TestTUILinks_URLsInNotesAreFoundInOrderWithoutPunctuationOrRepeats(t *testing.T) {
	t.Parallel()

	text := "PR https://github.com/o/r/pull/7. Also (see https://example.com/a?b=1&c=2), again https://github.com/o/r/pull/7 " +
		"and ftp://example.com/x, javascript:alert(1), http://, \"https://quoted.example/q\""
	assert.Equal(t, []string{"https://github.com/o/r/pull/7", "https://example.com/a?b=1&c=2", "https://quoted.example/q"}, tuiLinksIn(text))
	assert.Empty(t, tuiLinksIn("no links here"))
}

func TestTUILinks_OnlyAnAbsoluteHTTPURLWithAHostGoesToTheOpener(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"http://a.example", "HTTPS://a.example/x?y=1#z"} {
		_, got := tuiWebURL(ok)
		assert.True(t, got, ok)
	}
	for _, bad := range []string{
		"", "-oProxyCommand=x", "--help", "javascript:alert(1)", "file:///etc/passwd", "ftp://a.example", "http://", "https:///x",
		"https://a.example/ x", "https://a.example/\nx", "https://a.example/\x1b[0m", "docs/plan.md", " https://a.example",
	} {
		_, got := tuiWebURL(bad)
		assert.False(t, got, bad)
	}
}

func TestTUILinks_AMergeTaskListsItsPRFromTheNotesAndEnterOpensIt(t *testing.T) {
	t.Parallel()

	f := linkFake(tuiPRNote)
	m := openBlockedTask(t, f, 100, 30)
	view := plain(m)
	viewHas(t, view, "LINKS", "▤ https://github.com/example/repo/pull", "⏎ open it in the browser", "⏎ open")
	assert.NotContains(t, view, "None linked.")
	settle(m, press(m, "enter"))
	assert.Equal(t, []string{"https://github.com/example/repo/pull/7"}, f.opens)
	assert.Empty(t, f.reads, "a web link is not read as a document")
	assert.Equal(t, screenItem, m.screen)
	assert.Contains(t, plain(m), "opened https://github.com/example/repo/pull/7")
}

func TestTUILinks_AFailedOpenIsSaidInTheStatusLine(t *testing.T) {
	t.Parallel()

	f := linkFake(tuiPRNote)
	f.openErr = errors.New("exec: \"open\": executable file not found")
	m := openBlockedTask(t, f, 100, 30)
	settle(m, press(m, "enter"))
	assert.Contains(t, plain(m), "could not open https://github.com/example/repo/pull/7: exec")
}

func TestTUILinks_TheGateLinkAndTheNoteURLsAreAllListedAndTabPicksOne(t *testing.T) {
	t.Parallel()

	f := linkFake("Plan is at https://example.com/plan and the PR is https://example.com/pr/9")
	taskLink(&f.list, tuiDocLink)
	m := openSignOff(t, f, 120, 35)
	settle(m, m.showCmd(m.item.wait))
	assert.Equal(t, []string{tuiDocLink, "https://example.com/plan", "https://example.com/pr/9"}, m.itemLinks(&m.item))
	viewHas(t, plain(m), "▸ login-plan.md", "▤ https://example.com/plan", "link 1 of 3", "⏎ read it here")
	press(m, "tab")
	viewHas(t, plain(m), "▸ https://example.com/plan", "link 2 of 3", "⏎ open it in the browser")
	press(m, "tab")
	press(m, "tab")
	assert.Equal(t, tuiDocLink, m.selectedLink(), "tab wraps round")
	press(m, "shift+tab")
	assert.Equal(t, "https://example.com/pr/9", m.selectedLink())
	settle(m, press(m, "enter"))
	assert.Equal(t, []string{"https://example.com/pr/9"}, f.opens)
	press(m, "tab")
	settle(m, press(m, "enter"))
	assert.Equal(t, screenDoc, m.screen, "the gate link, a local .md, still opens in the reader")
	assert.Equal(t, []string{tuiDocLink}, f.reads)
}

func TestTUILinks_TabOnASignOffWithOneLinkDoesNothingAndItsAnswerKeysStillWork(t *testing.T) {
	t.Parallel()

	m := openSignOff(t, docFake(tuiDocSample), 80, 24)
	press(m, "tab")
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, ansKeys, m.item.ans.mode)
	press(m, "a")
	assert.Equal(t, ansEditing, m.item.ans.mode, "a opens the editor")
}

func TestTUILinks_YCopiesTheSelectedLinkWithOSC52(t *testing.T) {
	t.Parallel()

	f := linkFake(tuiPRNote)
	m := openBlockedTask(t, f, 100, 30)
	cmd := press(m, "Y")
	require.NotNil(t, cmd)
	assert.Equal(t, tea.SetClipboard("https://github.com/example/repo/pull/7")(), cmd())
	assert.Contains(t, plain(m), "sent to the clipboard (OSC 52): https://github.com/example/repo/pull/7")
	assert.Empty(t, f.opens)
}

func TestTUILinks_YIsNothingWithoutALink(t *testing.T) {
	t.Parallel()

	m := openBlockedTask(t, linkFake("nothing linked"), 100, 30)
	assert.Nil(t, press(m, "Y"))
	assert.NotContains(t, plain(m), "None linked")
	assert.Nil(t, press(m, "enter"))
}

func TestTUILinks_ALinkThatLooksLikeAnOptionIsShownButNeverOpened(t *testing.T) {
	t.Parallel()

	f := linkFake("")
	setTaskLink(f, "--help")
	m := openSignOff(t, f, 100, 30)
	assert.Nil(t, press(m, "enter"))
	assert.Empty(t, f.opens)
	assert.Empty(t, f.reads)
	viewHas(t, plain(m), "--help", "not a .md file")
}

func TestTUILinks_TheHelpAndTheHintsNameTheLinkKeys(t *testing.T) {
	t.Parallel()

	m := openBlockedTask(t, linkFake(tuiPRNote+" and https://example.com/two"), 120, 35)
	viewHas(t, plain(m), "⏎ open", "tab link", "Y copy")
	press(m, "?")
	viewHas(t, plain(m), "read or open the link", "next link"[:0]+"link", "copy")
}

func TestTUILinks_ManyLinksShowAWindowAroundTheSelection(t *testing.T) {
	t.Parallel()

	notes := ""
	for i := range 9 {
		notes += "https://example.com/" + string(rune('a'+i)) + " "
	}
	m := openBlockedTask(t, linkFake(notes), 100, 40)
	for range 7 {
		press(m, "tab")
	}
	view := plain(m)
	viewHas(t, view, "▸ https://example.com/h", "link 8 of 9")
	assert.NotContains(t, view, "▤ https://example.com/a")
	assert.NotContains(t, view, "▸ https://example.com/a")
}
