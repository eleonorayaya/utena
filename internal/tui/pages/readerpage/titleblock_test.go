package readerpage_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/pages/readerpage"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func workList(items ...api.WorkItem) *work.Store {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items}})
	return &s
}

// openOn opens the reader on item t1 with the work list w, at the width.
func openOn(t *testing.T, w *work.Store, width int, threads []api.Comment, body string) *reader {
	t.Helper()
	f := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "a.txt", Body: body}}})
	a, c := artifacts.New(f), comments.New(tuitest.NewFakeComments(threads...))
	r := &reader{t: t, art: &a, cmts: &c, page: readerpage.New("t1", "a.txt", &a, &c, tuitest.PlainTheme()).WithWork(w)}
	r.run(r.page.Init())
	r.send(tea.WindowSizeMsg{Width: width, Height: 12})
	return r
}

var tasks = []api.WorkItem{
	{ID: "g1", Title: "Reader redesign"},
	{ID: "t1", Title: "Title block", Parent: "g1"},
}

func TestTheTitleBlockNamesTheFileItsVersionTheTaskAndTheGoal(t *testing.T) {
	r := openOn(t, workList(tasks...), 60, nil, "# Plan")
	rows := strings.Split(r.text(), "\n")
	require.GreaterOrEqual(t, len(rows), 3)
	assert.Regexp(t, "^a.txt +v1 of 1", rows[0])
	assert.Equal(t, "on Title block  t1 · Reader redesign", rows[1])
}

func TestTheTitleBlockKeepsTheTaskIDWhenNarrow(t *testing.T) {
	for _, w := range []int{120, 80, 40} {
		r := openOn(t, workList(tasks...), w, nil, "# Plan")
		assert.Contains(t, strings.Split(r.text(), "\n")[1], "on Title block  t1", w)
	}
}

func TestTheTitleBlockKeepsTheTaskIDWhenTheTaskTitleIsLongOnAPhone(t *testing.T) {
	long := strings.Repeat("t", 53)
	w := workList(api.WorkItem{ID: "g1", Title: "Reader redesign"}, api.WorkItem{ID: "t1", Title: long, Parent: "g1"})
	for _, width := range []int{40, 30} {
		r := openOn(t, w, width, nil, "# Plan")
		line := strings.Split(r.text(), "\n")[1]
		assert.Contains(t, line, "…  t1", width)
		assert.LessOrEqual(t, ansi.StringWidth(line), width, width)
	}
}

func TestTheTitleBlockCountsTheCommentsNotSent(t *testing.T) {
	one := []api.Comment{draft(1, 1, 1, "mine")}
	r := openOn(t, workList(tasks...), 60, one, "a\nb")
	assert.Equal(t, "1 comment · not sent", strings.Split(r.text(), "\n")[2])

	two := []api.Comment{draft(1, 1, 1, "mine"), draft(2, 2, 2, "too")}
	r = openOn(t, workList(tasks...), 60, two, "a\nb")
	assert.Equal(t, "2 comments · not sent", strings.Split(r.text(), "\n")[2])
}

func TestTheTitleBlockSaysNothingOfCommentsWhenThereAreNone(t *testing.T) {
	r := openOn(t, workList(tasks...), 60, nil, "a")
	assert.NotContains(t, r.text(), "comment")
}

func TestTheBodyKeepsItsRowsWhateverTheTitleBlockTakes(t *testing.T) {
	r := openOn(t, workList(tasks...), 60, []api.Comment{draft(1, 1, 1, "mine")}, strings.Repeat("line\n\n", 30))
	assert.LessOrEqual(t, len(strings.Split(r.text(), "\n")), 12)
}

func TestTheTitleIsTheBreadcrumbGoalTaskFile(t *testing.T) {
	r := openOn(t, workList(tasks...), 60, nil, "a")
	assert.Equal(t, "Reader redesign › Title block › a.txt", r.page.Title())
}

func TestTheBreadcrumbDropsWhatTheWorkListLacks(t *testing.T) {
	r := openOn(t, workList(tasks[1]), 60, nil, "a")
	assert.Equal(t, "Title block › a.txt", r.page.Title(), "no goal in the list")

	r = openOn(t, workList(), 60, nil, "a")
	assert.Equal(t, "a.txt", r.page.Title(), "no task in the list")
	assert.NotContains(t, r.text(), "on ")
}

func TestLineModeUsesTheWholeColumnWhenNoThreadsSitBesideTheText(t *testing.T) {
	long := strings.Repeat("word ", 20) + "END"
	r := openOn(t, workList(tasks...), 120, nil, long)
	r.send(tuitest.Key('v'))
	var rows []string
	for _, l := range strings.Split(r.text(), "\n") {
		if strings.Contains(l, "word") || strings.Contains(l, "END") {
			rows = append(rows, l)
		}
	}
	require.Len(t, rows, 1, "103 cells of text fit one row of 120")
	assert.Contains(t, rows[0], "END")
}

func TestLineModeKeepsTheLeftColumnWhenAThreadSitsBesideTheText(t *testing.T) {
	long := strings.Repeat("word ", 20) + "END"
	r := openOn(t, workList(tasks...), 120, []api.Comment{thread(1, 1, 1, "needs a source")}, long)
	r.send(tuitest.Key('v'))
	var rows []string
	for _, l := range strings.Split(r.text(), "\n") {
		if strings.Contains(l, "word") || strings.Contains(l, "END") {
			rows = append(rows, l)
		}
	}
	assert.Greater(t, len(rows), 1, "wrapped in the left column")
	assert.Contains(t, r.text(), "│ #1 ann  line 1")
}
