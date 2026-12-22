package diffpage_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

const (
	v1 = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n keep\n-old line\n+new line\n"
	v2 = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,3 +1,3 @@\n keep\n-old line\n+new line\n tail\n"
)

func two(n int) *int { return &n }

// openThreads opens the diff at its second version, whose threads include ones written on the first.
func openThreads(t *testing.T, width int) (*frame, *tuitest.FakeComments) {
	return openThreadsIn(t, tuitest.PlainTheme(), width)
}

func openThreadsIn(t *testing.T, th *theme.Theme, width int) (*frame, *tuitest.FakeComments) {
	fake := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {
		{Name: "diff-utena", Body: v1, ContentType: diff.ContentType, At: at},
		{Name: "diff-utena", Body: v2, ContentType: diff.ContentType, At: at},
	}})
	fc := tuitest.NewFakeComments(
		api.Comment{
			Number: 1, Artifact: "diff-utena", Version: 1, LineFrom: 7, LineTo: 7, CurVersion: 2, CurFrom: two(7), CurTo: two(7), Author: "rev", Body: "why this?", Sent: true,
			Replies: []api.CommentReply{{Author: "impl", Body: "because"}},
		},
		api.Comment{
			Number: 2, Artifact: "diff-utena", Version: 1, LineFrom: 6, LineTo: 6, CurVersion: 2, CurFrom: two(6), CurTo: two(6), Author: "rev", Body: "drop it", Sent: true,
			Resolved: &api.CommentResolved{By: "impl", In: 2},
		},
		api.Comment{Number: 3, Artifact: "diff-utena", Version: 2, LineFrom: 8, LineTo: 8, CurVersion: 2, Author: "me", Body: "needs a test"},
		api.Comment{Number: 4, Artifact: "diff-utena", Version: 1, LineFrom: 9, LineTo: 9, CurVersion: 2, Outdated: true, Quote: "gone line", Author: "rev", Body: "left behind", Sent: true},
	)
	d, c := diff.New(fake), comments.New(fc)
	f := &frame{t: t, d: &d, c: &c, page: diffpage.New("t1", &d, th).WithComments(&c)}
	f.send(common.FullscreenMsg{On: true}) // side by side only in fullscreen
	f.send(tea.WindowSizeMsg{Width: width, Height: 40})
	f.run(f.page.Init())
	return f, fc
}

func rowOf(t *testing.T, text, sub string) (int, []string) {
	rows := strings.Split(text, "\n")
	for i, r := range rows {
		if strings.Contains(r, sub) {
			return i, rows
		}
	}
	require.Failf(t, "row not found", "%q in\n%s", sub, text)
	return 0, nil
}

func TestThreadsAreUnderTheirLinesAndCountedInTheSummaryAcrossTwoVersions(t *testing.T) {
	f, fc := openThreads(t, 70)
	assert.Equal(t, []string{"list t1 diff-utena 2"}, fc.Calls()[:1], "the threads of the latest version are read, those written on the first come with it")
	got := f.text()
	top := strings.Split(got, "\n")
	assert.Equal(t, "1 file +1 −1   2 open · 1 draft · 1 resolved · 1 outdated", strings.TrimSpace(top[0]))
	assert.Empty(t, strings.TrimSpace(top[1]), "the counts have no row of their own")

	i, rows := rowOf(t, got, "+new line")
	assert.Contains(t, rows[i+1], "│ #1 rev")
	assert.Contains(t, rows[i+2], "why this?")
	assert.Contains(t, rows[i+3], "↳ impl: because")
	i, rows = rowOf(t, got, "-old line")
	assert.Contains(t, rows[i+1], "✓ #2 rev resolved in v2 · drop it")
	i, rows = rowOf(t, got, " tail")
	assert.Contains(t, rows[i+1], "┆ draft · not sent")
	assert.Contains(t, rows[i+2], "needs a test")
	i, rows = rowOf(t, got, "rev · outdated")
	assert.Contains(t, rows[i+1], "gone line", "an outdated thread quotes its old lines")
	assert.Contains(t, rows[i+2], "left behind")
}

func TestTheVersionAndTimeGiveWayToTheCountsWhereTheSummaryIsTooNarrow(t *testing.T) {
	const counts = "1 file +1 −1   2 open · 1 draft · 1 resolved · 1 outdated"
	right := "diff v2 · " + at.Local().Format("15:04")
	for width, want := range map[int]string{73: counts + " " + right, 72: counts} {
		f, _ := openThreads(t, width)
		assert.Equal(t, want, strings.TrimSpace(strings.Split(f.text(), "\n")[0]), "at width %d", width)
	}
}

func TestAnOutdatedThreadWithNoCodeInTheFirstFileToSitAboveIsNotCounted(t *testing.T) {
	for name, body := range map[string]string{
		"no files":                 "",
		"a binary file first":      "diff --git a/a.png b/a.png\nBinary files a/a.png and b/a.png differ\n" + v1,
		"a rename-only file first": "diff --git a/a b/b\nsimilarity index 100%\nrename from a\nrename to b\n" + v1,
	} {
		t.Run(name, func(t *testing.T) {
			fc := tuitest.NewFakeComments(api.Comment{Number: 4, Artifact: "diff-utena", Version: 1, LineFrom: 7, LineTo: 7, CurVersion: 2, Outdated: true, Quote: "gone line", Author: "rev", Body: "left behind", Sent: true})
			d, c := diff.New(tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {
				{Name: "diff-utena", Body: v1, ContentType: diff.ContentType, At: at},
				{Name: "diff-utena", Body: body, ContentType: diff.ContentType, At: at},
			}})), comments.New(fc)
			f := &frame{t: t, d: &d, c: &c, page: diffpage.New("t1", &d, tuitest.PlainTheme()).WithComments(&c)}
			f.send(tea.WindowSizeMsg{Width: 80, Height: 20})
			f.run(f.page.Init())
			assert.Contains(t, f.text(), "diff v2")
			assert.NotContains(t, f.text(), "left behind")
			assert.NotContains(t, f.text(), "open ·")
		})
	}
}

func TestTheWholeSummaryRowIsOnTheRaisedBackground(t *testing.T) {
	th := tuitest.RoleTheme()
	bg, _, _ := strings.Cut(strings.TrimPrefix(lipgloss.NewStyle().Background(th.Color(theme.RoleBgRaised)).Render("x"), "\x1b["), "m")
	for _, width := range []int{40, 65, 100} { // the counts cut, the version left out, everything
		f, _ := openThreadsIn(t, th, width)
		row, _, _ := strings.Cut(f.page.View(), "\n")
		assert.Equal(t, width, ansi.StringWidth(row))
		for _, piece := range strings.Split(row, "\x1b[m") {
			if ansi.Strip(piece) != "" {
				assert.Contains(t, piece, bg, "at width %d", width)
			}
		}
	}
}

func TestThreadsSitInTheHalfOfTheirSideInSideBySide(t *testing.T) {
	f, _ := openThreads(t, 130)
	got := f.text()
	i, rows := rowOf(t, got, "#1 rev")
	assert.Greater(t, strings.Index(rows[i], "#1 rev"), 65, "on the new side: the right half")
	assert.Contains(t, rows[i], "│", "the faint bar between the halves stays")
	i, rows = rowOf(t, got, "resolved in v2")
	j := strings.Index(rows[i], "resolved in v2")
	assert.Less(t, j, 65, "on the old side: the left half")
	assert.Greater(t, strings.LastIndex(rows[i], "│"), j, "the faint bar between the halves stays")
}

func TestADraftAndAnOutdatedThreadInSideBySide(t *testing.T) {
	f, _ := openThreads(t, 130)
	got := f.text()
	i, rows := rowOf(t, got, "┆ draft · not sent")
	assert.Greater(t, strings.Index(rows[i], "┆"), 65, "a draft on a context line is in the right half")
	assert.Contains(t, rows[i+1], "needs a test")
	i, rows = rowOf(t, got, "rev · outdated")
	assert.Less(t, i, 8, "an outdated thread is above the first row of code")
	assert.Contains(t, rows[i+1], "gone line")
	assert.Contains(t, rows[i+2], "left behind")
}

func TestAThreadOnNoLineOfCodeIsNotCounted(t *testing.T) {
	fc2 := tuitest.NewFakeComments(api.Comment{Number: 9, Artifact: "diff-utena", Version: 1, LineFrom: 4, LineTo: 4, CurVersion: 1, Author: "rev", Body: "on the hunk header", Sent: true})
	d, c := diff.New(tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "diff-utena", Body: v2, ContentType: diff.ContentType, At: at}}})), comments.New(fc2)
	g := &frame{t: t, d: &d, c: &c, page: diffpage.New("t1", &d, tuitest.PlainTheme()).WithComments(&c)}
	g.send(tea.WindowSizeMsg{Width: 70, Height: 20})
	g.run(g.page.Init())
	assert.NotContains(t, g.text(), "open ·")
	assert.NotContains(t, g.text(), "hunk header")
}

func TestAnUnlistedDiffShowsNoThreadRowsAndNoCounts(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	assert.NotContains(t, f.text(), "open ·")
}
