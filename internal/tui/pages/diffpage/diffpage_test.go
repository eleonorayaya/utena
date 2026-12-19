package diffpage_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/help"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

const text = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,2 +1,2 @@
 keep
-old line
+new line
diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1 +1,30 @@
-x
` + "+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+y\n+LAST\n"

// frame plays the frame for the page: it turns the page's request into a store call and gives the answer to the
// store and to the page.
type frame struct {
	t    *testing.T
	d    *diff.Store
	c    *comments.Store
	page common.Page
	sent []tea.Msg
}

func (f *frame) send(msg tea.Msg) {
	var cmd tea.Cmd
	f.page, cmd = f.page.Update(msg)
	f.run(cmd)
}

func (f *frame) run(cmd tea.Cmd) {
	for cmd != nil {
		out := cmd()
		cmd = nil
		switch m := out.(type) {
		case diff.FetchMsg:
			*f.d, cmd = f.d.Fetch(m.Item)
		case diff.Fetched:
			*f.d, _ = f.d.Update(m)
			f.page, cmd = f.page.Update(m)
		case comments.ListMsg:
			*f.c, cmd = f.c.List(m.Ref)
		case comments.Listed:
			*f.c, cmd = f.c.Update(m)
			f.page, _ = f.page.Update(m)
		default:
			f.sent = append(f.sent, out)
		}
	}
}

func (f *frame) text() string { return ansi.Strip(f.page.View()) }

func open(t *testing.T, th *theme.Theme, fake *tuitest.FakeArtifacts) *frame {
	d := diff.New(fake)
	f := &frame{t: t, d: &d, page: diffpage.New("t1", &d, th)}
	f.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	f.run(f.page.Init())
	return f
}

var at = time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)

// diffs is a task with one repo's diff artifact.
func diffs(texts map[string]string) *tuitest.FakeArtifacts {
	var vs []tuitest.Version
	for repo, text := range texts {
		vs = append(vs, tuitest.Version{Name: "diff-" + repo, Body: text, ContentType: diff.ContentType, At: at})
	}
	return tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": vs})
}

func TestOpeningTheDiffShowsTheSummaryTheFileHeaderAndTheFirstOnesHunks(t *testing.T) {
	fake := diffs(map[string]string{"utena": text})
	f := open(t, tuitest.PlainTheme(), fake)
	f.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	assert.Equal(t, []string{"list t1", "read t1 diff-utena 1"}, fake.Calls())
	got := f.text()
	lines := strings.Split(got, "\n")
	assert.Regexp(t, "^2 files \\+30 −2 +diff v1 · "+at.Local().Format("15:04")+"$", strings.TrimSpace(lines[0]))
	assert.Empty(t, strings.TrimSpace(lines[1]))
	assert.Regexp(t, "^a.go \\+1 -1 +1 of 2$", strings.TrimSpace(lines[2]))
	assert.NotContains(t, got, "Diff t1", "the page has no title of its own")
	assert.NotContains(t, got, "utena", "no repo row for one repo")
	assert.NotContains(t, got, "b.go")
	assert.NotContains(t, got, "@@")
	assert.Contains(t, got, "▸   1  keep")
	assert.Contains(t, got, "   2 -old line")
	assert.Contains(t, got, "   2 +new line")
	assert.NotContains(t, got, "+LAST")
}

func TestAddedAndRemovedLinesAreDrawnInTheirRoles(t *testing.T) {
	th := tuitest.Theme()
	f := open(t, th, diffs(map[string]string{"utena": text}))
	view := f.page.View()
	for sign, role := range map[string]theme.Role{"+": theme.RoleAdded, "-": theme.RoleRemoved} {
		assert.Contains(t, view, lipgloss.NewStyle().Foreground(th.Color(theme.RoleLineNumber)).Background(diffpage.Tint(th, role, 20)).Render("   2 "+sign), "the number and the sign are faint, on the stronger gutter tint")
	}
	tuitest.RequireFg(t, th, view, theme.RoleText, "keep")
}

// band is text drawn on the tint of a role, as the page draws an added or removed line.
func band(th *theme.Theme, role theme.Role, text string) string {
	return lipgloss.NewStyle().Foreground(th.Color(theme.RoleText)).Background(diffpage.Tint(th, role, 12)).Render(text)
}

func TestAddedAndRemovedLinesSitOnATintedBandOfTheirRoleAndContextDoesNot(t *testing.T) {
	th := tuitest.RoleTheme()
	f := open(t, th, diffs(map[string]string{"utena": text}))
	view := f.page.View()
	assert.Contains(t, view, band(th, theme.RoleAdded, "new"))
	assert.Contains(t, view, band(th, theme.RoleRemoved, "old"))
	assert.NotEqual(t, diffpage.Tint(th, theme.RoleAdded, 12), diffpage.Tint(th, theme.RoleRemoved, 12))
	assert.NotContains(t, view, band(th, theme.RoleAdded, "keep"))
	assert.NotContains(t, view, band(th, theme.RoleRemoved, "keep"))
}

func TestAContextLineSitsOnTheRaisedGutterAndNoTint(t *testing.T) {
	th := tuitest.RoleTheme()
	view := open(t, th, diffs(map[string]string{"utena": text})).page.View()
	gutter := lipgloss.NewStyle().Foreground(th.Color(theme.RoleLineNumber)).Background(th.Color(theme.RoleBgRaised))
	assert.Contains(t, view, gutter.Render("   1  "))
}

func TestCodeIsHighlightedByTheFilesLanguageOverTheTint(t *testing.T) {
	th := tuitest.RoleTheme()
	body := "--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-x\n+return 1\n"
	f := open(t, th, diffs(map[string]string{"utena": body}))
	on := func(role theme.Role, s string) string {
		return lipgloss.NewStyle().Foreground(th.Color(role)).Background(diffpage.Tint(th, theme.RoleAdded, 12)).Render(s)
	}
	view := f.page.View()
	assert.Contains(t, view, on(theme.RoleMark, "return"), "a keyword has the keyword role, on the added tint")
	assert.Contains(t, view, on(theme.RoleSynNumber, "1"), "a number has the number role")
}

func TestALongLineWrapsOntoMoreRowsAndLosesNothing(t *testing.T) {
	long := strings.Repeat("0123456789", 8)
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": "--- a/a\n+++ b/a\n@@ -0,0 +1 @@\n+" + long + "\n"}))
	rows := strings.Split(f.text(), "\n")
	var got string
	for _, r := range rows {
		if strings.Contains(r, "0123") || strings.Contains(r, "↪") {
			got += strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(r, "▸")), "1"))
		}
	}
	got = strings.NewReplacer("+", "", "↪", "", "▸", "", " ", "").Replace(got)
	assert.Equal(t, long, got)
	assert.Contains(t, f.text(), "↪")
}

const twoHunks = "--- a/a\n+++ b/a\n@@ -1 +1 @@\n-a\n+b\n@@ -40 +40 @@\n-c\n+d\n" +
	"@@ -80 +80 @@\n-e\n+f\n"

func TestBracketCAndBracketCMoveBetweenHunks(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": twoHunks}))
	f.send(tea.WindowSizeMsg{Width: 40, Height: 8}) // the viewport is 4 rows, under the header and one file
	assert.Contains(t, f.text(), "-a")
	f.send(tuitest.Key(']'))
	f.send(tuitest.Key('c'))
	got := f.text()
	assert.NotContains(t, got, "-a")
	assert.Contains(t, got, "⋯ 38 unchanged lines")
	f.send(tuitest.Key(']'))
	f.send(tuitest.Key('c'))
	assert.Contains(t, f.text(), "⋯ 39 unchanged lines")
	f.send(tuitest.Key('['))
	f.send(tuitest.Key('c'))
	assert.Contains(t, f.text(), "⋯ 38 unchanged lines")
}

func TestBracketFMovesBetweenFilesLikeNAndP(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tuitest.Key(']'))
	f.send(tuitest.Key('f'))
	assert.Contains(t, f.text(), "b.go +29 -1")
	f.send(tuitest.Key('['))
	f.send(tuitest.Key('f'))
	assert.Contains(t, f.text(), "a.go +1 -1")
}

func TestTheKeyBarListsLineFileHunkAndScrollKeys(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	var got []string
	for _, b := range f.page.Keys().ShortHelp() {
		got = append(got, b.Help().Key+" "+b.Help().Desc)
	}
	assert.Equal(t, []string{"j next line", "k previous line", "n next file", "p previous file", "]c next hunk", "[c previous hunk", "pgup scroll up", "pgdn scroll down", "t files", "esc back"}, got)
}

func barOf(km keymap.KeyMap) string {
	var b keybar.Model
	b, _ = b.Update(tea.WindowSizeMsg{Width: 200, Height: 1})
	return ansi.Strip(b.View(tuitest.PlainTheme(), "", km))
}

func TestTheKeyBarHasNoNavigationKeysButKeepsTheSideKeysOfASideBySideDiff(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(common.FullscreenMsg{On: true})
	f.send(tea.WindowSizeMsg{Width: 130, Height: 12})
	got := barOf(f.page.Keys())
	for _, s := range []string{"next line", "previous line", "scroll up", "scroll down"} {
		assert.NotContains(t, got, s)
	}
	assert.Contains(t, got, "n next file")
	assert.Contains(t, got, "h old side")
	assert.Contains(t, got, "l new side")
	assert.Contains(t, got, "esc back")
}

func TestNAndPMoveBetweenFilesAndStopAtTheEnds(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tuitest.Key('p'))
	assert.Contains(t, f.text(), "1 of 2")
	f.send(tuitest.Key('n'))
	got := f.text()
	assert.Contains(t, got, "b.go +29 -1")
	assert.Contains(t, got, "-x")
	assert.NotContains(t, got, "old line")
	f.send(tuitest.Key('n'))
	assert.Contains(t, f.text(), "2 of 2")
	f.send(tuitest.Key('p'))
	assert.Contains(t, f.text(), "1 of 2")
}

func TestJScrollsTheHunksOfTheFile(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tuitest.Key('n'))
	assert.NotContains(t, f.text(), "+LAST")
	for range 40 {
		f.send(tuitest.Key('j'))
	}
	got := f.text()
	assert.Contains(t, got, "+LAST")
	assert.NotContains(t, got, "-x")
	f.send(tuitest.Key('p'))
	f.send(tuitest.Key('n'))
	assert.Contains(t, f.text(), "-x", "a file opens at its top")
}

func TestAFailedFetchIsAnErrorLineAndRRetriesIt(t *testing.T) {
	fake := diffs(map[string]string{"utena": text})
	fake.ListErr = errors.New("server down")
	f := open(t, tuitest.PlainTheme(), fake)
	got := f.text()
	assert.Contains(t, got, "Diff failed (r to retry): server down")
	fake.ListErr = nil
	f.send(tuitest.Key('r'))
	got = f.text()
	assert.NotContains(t, got, "Diff failed")
	assert.Contains(t, got, "1 of 2")
	assert.Equal(t, []string{"list t1", "list t1", "read t1 diff-utena 1"}, fake.Calls())
}

func TestARefreshThatFailsKeepsTheFilesBelowTheError(t *testing.T) {
	fake := diffs(map[string]string{"utena": text})
	f := open(t, tuitest.PlainTheme(), fake)
	fake.ListErr = errors.New("blip")
	f.send(tuitest.Key('r'))
	got := f.text()
	assert.Contains(t, got, "Diff failed (r to retry): blip")
	assert.Contains(t, got, "1 of 2")
}

func TestAnEmptyDiffSaysSo(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": ""}))
	assert.Contains(t, f.text(), "No changes.")
}

func TestATaskWithoutDiffArtifactsSaysWhenTheyComeAndOffersNoFiles(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: "x"}}}))
	assert.Contains(t, f.text(), "No diff yet: the agent attaches it")
	assert.NotContains(t, f.text(), "▸")
}

func TestFilesAreGroupedUnderTheirRepoWithWhenTheDiffWasTaken(t *testing.T) {
	d := diff.New(diffs(map[string]string{"utena": text, "docs": "--- a/readme\n+++ b/readme\n@@ -1 +1 @@\n-a\n+b\n"}))
	f := &frame{t: t, d: &d, page: diffpage.New("t1", &d, tuitest.PlainTheme())}
	f.send(tea.WindowSizeMsg{Width: 70, Height: 12})
	f.run(f.page.Init())
	got := f.text()
	assert.Regexp(t, "(?s)3 files \\+31 −3.*readme \\+1 -1 +1 of 3", got)
	f.send(tuitest.Key('n'))
	assert.Contains(t, f.text(), "a.go +1 -1")
	assert.Contains(t, f.text(), "2 of 3", "the next file is the next repo's first")
	assert.Contains(t, f.text(), "-old line")
}

func TestOpeningTheDiffPageRequestsTheDiffOfTheTaskInInit(t *testing.T) {
	d := diff.New(nil)
	page := diffpage.New("t1", &d, tuitest.PlainTheme())
	cmd := page.Init()
	require.NotNil(t, cmd)
	assert.Equal(t, diff.FetchMsg{Item: "t1"}, cmd())
}

func TestEscGoesBack(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(nil))
	f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.Len(t, f.sent, 1)
	assert.Equal(t, common.PopMsg{}, f.sent[0])
}

func TestJAndKMoveTheCursorALineAndStopAtTheEnds(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tuitest.Key('k'))
	assert.Contains(t, f.text(), "▸   1  keep")
	f.send(tuitest.Key('j'))
	got := f.text()
	assert.Contains(t, got, "▸   2 -old line")
	assert.Equal(t, 1, strings.Count(got, "▸"))
	f.send(tuitest.Key('j'))
	f.send(tuitest.Key('j'))
	assert.Contains(t, f.text(), "▸   2 +new line", "the cursor stays on the last line")
	f.send(tuitest.Key('k'))
	assert.Contains(t, f.text(), "▸   2 -old line")
}

func TestTheCursorMovesByAPageWithPgDnAndPgUp(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tuitest.Key('n'))
	f.send(tea.KeyPressMsg{Code: tea.KeyPgDown})
	got := f.text()
	assert.NotContains(t, got, "▸   1 -x", "the cursor left the first line")
	assert.Equal(t, 1, strings.Count(got, "▸"))
	f.send(tea.KeyPressMsg{Code: tea.KeyPgUp})
	assert.Contains(t, f.text(), "▸   1 -x")
}

func TestTheSummaryAndFileHeaderStayWhileTheHunksScroll(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tuitest.Key('n'))
	for range 30 {
		f.send(tuitest.Key('j'))
	}
	lines := strings.Split(f.text(), "\n")
	assert.Contains(t, lines[0], "2 files +30 −2")
	assert.Contains(t, lines[2], "b.go +29 -1")
	assert.Contains(t, f.text(), "+LAST")
}

func TestBracketCPutsTheCursorOnTheFirstLineOfTheHunk(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": twoHunks}))
	f.send(tuitest.Key(']'))
	f.send(tuitest.Key('c'))
	assert.Contains(t, f.text(), "▸  40 -c")
	f.send(tuitest.Key('j'))
	f.send(tuitest.Key('['))
	f.send(tuitest.Key('c'))
	assert.Contains(t, f.text(), "▸  40 -c")
	f.send(tuitest.Key('['))
	f.send(tuitest.Key('c'))
	assert.Contains(t, f.text(), "▸   1 -a")
}

func TestTabAndShiftTabNoLongerMoveBetweenFiles(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Contains(t, f.text(), "1 of 2")
	f.send(tuitest.Key('n'))
	f.send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	assert.Contains(t, f.text(), "2 of 2")
}

func TestViewChangesNoState(t *testing.T) {
	f := open(t, tuitest.Theme(), diffs(map[string]string{"utena": text}))
	first := f.page.View()
	assert.Equal(t, first, f.page.View())
	assert.Equal(t, first, f.page.View(), "a second View of the same page draws the same")
	assert.Equal(t, 1, strings.Count(ansi.Strip(first), "+new line"))
	before := diffpage.DrawnCount(f.page)
	f.page.View()
	assert.Equal(t, before, diffpage.DrawnCount(f.page))
	assert.NotZero(t, before)
}

func TestSeparatorsBetweenHunksShowHowManyLinesTheyHideAndTheFunctionContext(t *testing.T) {
	body := "--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@ func First()\n-a\n+b\n@@ -40 +40 @@ func Run(x int)\n-c\n+d\n@@ -80 +80 @@\n-e\n+f\n"
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": body}))
	f.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	got := f.text()
	assert.NotContains(t, got, "@@")
	i, j, k := strings.Index(got, "func First()"), strings.Index(got, "⋯ 38 unchanged lines · func Run(x int)"), strings.Index(got, "⋯ 39 unchanged lines")
	assert.Positive(t, i)
	assert.Greater(t, j, i)
	assert.Greater(t, k, j)
}

func TestAHunkWithNoFunctionContextOrGapHasNoSeparatorRow(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	lines := strings.Split(f.text(), "\n")
	assert.Contains(t, lines[3], "▸")
}

func TestAHunkBandIsDrawnMutedOnTheHunkRole(t *testing.T) {
	th := tuitest.Theme()
	f := open(t, th, diffs(map[string]string{"utena": "--- a/a\n+++ b/a\n@@ -1 +1 @@ func Run()\n-a\n+b\n@@ -9 +9 @@\n-c\n+d\n"}))
	f.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	view := f.page.View()
	band := lipgloss.NewStyle().Background(th.Color(theme.RoleDiffHunk)).Foreground(th.Color(theme.RoleTextMuted))
	assert.Contains(t, view, band.Render(" func Run()"+strings.Repeat(" ", 60-len(" func Run()"))), "the first hunk's band is full width on the hunk role")
	assert.Contains(t, view, band.Render(" ⋯ 7 unchanged lines"+strings.Repeat(" ", 60-ansi.StringWidth(" ⋯ 7 unchanged lines"))))
}

func TestABandHasNoBlankOrGapRowBesideIt(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": "--- a/a\n+++ b/a\n@@ -1 +1 @@ func Run()\n-a\n+b\n@@ -9 +9 @@\n-c\n+d\n"}))
	f.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	lines := strings.Split(f.text(), "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "⋯ 7 unchanged lines") })
	require.Positive(t, i)
	for _, l := range lines[i-1 : i+2] {
		assert.NotEmpty(t, strings.TrimSpace(l))
		assert.NotContains(t, l, "@@")
	}
	assert.Contains(t, lines[i-1], "+b")
	assert.Contains(t, lines[i+1], "-c")
}

func TestTheFirstHunkBandCountsTheLinesAboveIt(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": "--- a/a\n+++ b/a\n@@ -5 +5 @@ func Run()\n-a\n+b\n"}))
	f.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	got := f.text()
	assert.Contains(t, got, "⋯ 4 unchanged lines · func Run()")
	assert.NotContains(t, got, "@@")
}

func TestARowHasOneLineNumberThenTheSignOnPhoneWidthToo(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tea.WindowSizeMsg{Width: 59, Height: 12})
	got := f.text()
	assert.Contains(t, got, "▸   1  keep")
	assert.Contains(t, got, "    2 -old line")
	assert.Contains(t, got, "    2 +new line")
	f.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	assert.Contains(t, f.text(), "▸   1  keep", "the same one gutter at any width")
}

func TestUnderSixtyColumnsTheKeyBarIsFilesAndBackAndBGoesBack(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tea.WindowSizeMsg{Width: 59, Height: 12})
	var got []string
	for _, b := range f.page.Keys().ShortHelp() {
		got = append(got, b.Help().Key+" "+b.Help().Desc)
	}
	assert.Equal(t, []string{"n p file", "b back"}, got)
	f.send(tuitest.Key('b'))
	require.Len(t, f.sent, 1)
	assert.IsType(t, common.PopMsg{}, f.sent[0])
}

func TestBDoesNotGoBackFromTheWideLayout(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	f.send(tuitest.Key('b'))
	assert.Empty(t, f.sent)
}

func wide(t *testing.T, width int) *frame {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(common.FullscreenMsg{On: true})
	f.send(tea.WindowSizeMsg{Width: width, Height: 12})
	return f
}

func TestInThePanelTheRowsAreUnifiedAndTheTreeIsClosedAtAnyWidth(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tea.WindowSizeMsg{Width: 200, Height: 12})
	got := f.text()
	assert.NotContains(t, got, "│", "unified, not side by side")
	assert.NotContains(t, got, "+29 −1", "the tree is closed")
	for _, b := range f.page.Keys().ShortHelp() {
		assert.NotEqual(t, "tab", b.Help().Key, "the key bar has no tab in the panel")
	}
	f.send(key("t"))
	assert.Contains(t, f.text(), "+29 −1", "t opens the list over the rows")
}

func TestFullscreenAt200ColumnsIsSideBySideWithTheTreeOpenAndLeavingFullscreenGoesBack(t *testing.T) {
	f := wide(t, 200)
	got := f.text()
	assert.Regexp(t, "(?m)│ +2 -old line +  +2 \\+new line", got)
	assert.Contains(t, got, "+29 −1", "the tree pane is open")
	f.send(common.FullscreenMsg{On: false})
	got = f.text()
	assert.NotContains(t, got, "│")
	assert.NotContains(t, got, "+29 −1")
}

func TestTheEmptySideOfAnUnpairedRowIsOnTheRecessBackgroundWithNoGlyph(t *testing.T) {
	th := tuitest.RoleTheme()
	f := open(t, th, diffs(map[string]string{"utena": "--- a/a.go\n+++ b/a.go\n@@ -1 +0,0 @@\n-gone\n"}))
	f.send(common.FullscreenMsg{On: true})
	f.send(tea.WindowSizeMsg{Width: 120, Height: 12})
	view := f.page.View()
	require.NotNil(t, diffpage.Recess(th))
	assert.Contains(t, view, lipgloss.NewStyle().Background(diffpage.Recess(th)).Render(strings.Repeat(" ", 59)), "the empty side is a plain darker band")
	assert.NotContains(t, view, "╱")
}

func TestSideBySideHalvesHaveNoRuleBetweenThem(t *testing.T) {
	assert.NotContains(t, wide(t, 120).text(), "│")
}

func TestTheHalvesLineUpAtOddAndEvenWidthsWithA3CellGap(t *testing.T) {
	body := "--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-" + strings.Repeat("x", 400) + "\n+" + strings.Repeat("y", 400) + "\n"
	for _, width := range []int{120, 121, 122, 160, 161} {
		f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": body}))
		f.send(common.FullscreenMsg{On: true})
		f.send(tea.WindowSizeMsg{Width: width, Height: 30})
		var rows [][]rune
		for _, l := range strings.Split(f.text(), "\n") {
			if strings.Contains(l, "xx") {
				rows = append(rows, []rune(l))
			}
		}
		require.Greater(t, len(rows), 2, "width %d", width)
		first := slices.Index(rows[0], 'y')
		for _, r := range rows {
			assert.Equal(t, first, slices.Index(r, 'y'), "the right side starts in the same cell on every row at width %d", width)
		}
		lastX := -1
		for i, c := range rows[0] {
			if c == 'x' {
				lastX = i
			}
		}
		right := slices.Index(rows[0], '▸')
		require.Positive(t, right)
		assert.Equal(t, 2, right-lastX-1, "the left code ends 2 cells before the right cursor cell, a 3-cell gap to the right gutter at width %d", width)
	}
}

func TestFrom120ColumnsTheOldLineIsOnTheLeftAndTheNewOneOnTheRight(t *testing.T) {
	got := wide(t, 120).text()
	var row string
	for _, l := range strings.Split(got, "\n") {
		if strings.Contains(l, "old line") {
			row = l
		}
	}
	require.NotEmpty(t, row)
	assert.Regexp(t, "^ +2 -old line +  +2 \\+new line", row)
	assert.Regexp(t, "(?m)^ +1  keep +▸ +1  keep", got)
}

func TestUnder120ColumnsTheRowsAreUnified(t *testing.T) {
	got := wide(t, 119).text()
	assert.NotContains(t, got, "│")
	assert.Contains(t, got, "    2 -old line")
	assert.NotContains(t, got, "    2    2")
}

func TestHAndLSwitchTheSideAndJAndKMoveOverThatSidesLines(t *testing.T) {
	f := wide(t, 120)
	f.send(tuitest.Key('j'))
	assert.Regexp(t, "(?m)^ +2 -old line +▸ +2 \\+new line", f.text(), "the cursor starts on the new side")
	f.send(tuitest.Key('h'))
	assert.Regexp(t, "(?m)^▸ +2 -old line", f.text())
	f.send(tuitest.Key('j'))
	assert.Regexp(t, "(?m)^▸ +2 -old line", f.text(), "the old side has no line after the removed one")
	f.send(tuitest.Key('l'))
	assert.Regexp(t, "(?m) ▸ +2 \\+new line", f.text())
	f.send(tuitest.Key('k'))
	assert.Regexp(t, "(?m) ▸ +1  keep", f.text())
	assert.Equal(t, 1, strings.Count(f.text(), "▸"))
}

func TestTheKeyBarOffersTheSideKeysOnlyWhenTheRowsAreSideBySide(t *testing.T) {
	names := func(p common.Page) string {
		var s []string
		for _, b := range p.Keys().ShortHelp() {
			s = append(s, b.Help().Desc)
		}
		return strings.Join(s, ",")
	}
	assert.Contains(t, names(wide(t, 120).page), "old side")
	assert.NotContains(t, names(wide(t, 119).page), "old side")
}

const removalOnly = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,3 @@\n keep\n+added\n tail\n@@ -20,2 +21,0 @@\n-gone one\n-gone two\n"

func TestBracketCSkipsAHunkWithNoLineOnTheCursorsSide(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": removalOnly}))
	f.send(common.FullscreenMsg{On: true})
	f.send(tea.WindowSizeMsg{Width: 120, Height: 16})
	f.send(tuitest.Key(']'))
	f.send(tuitest.Key('c'))
	assert.Regexp(t, "(?m) ▸ +1  keep", f.text(), "the new side has no line in the second hunk, so the cursor stays")
	f.send(tuitest.Key('h'))
	f.send(tuitest.Key(']'))
	f.send(tuitest.Key('c'))
	assert.Regexp(t, "(?m)^▸ +20 -gone one", f.text(), "the old side has lines in it")
	f.send(tuitest.Key('['))
	f.send(tuitest.Key('c'))
	assert.Regexp(t, "(?m)^▸ +1  keep", f.text())
}

func TestSideBySideShowsNoHunkRangeAndOneGapRowAcrossBothHalves(t *testing.T) {
	body := "--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@ func First()\n-a\n+b\n@@ -40 +40 @@ func Run(x int)\n-c\n+d\n@@ -80 +80 @@\n-e\n+f\n"
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": body}))
	f.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	got := f.text()
	assert.NotContains(t, got, "@@")
	assert.Equal(t, 1, strings.Count(got, "⋯ 38 unchanged lines · func Run(x int)"))
	assert.Equal(t, 1, strings.Count(got, "⋯ 39 unchanged lines"))
	for _, l := range strings.Split(got, "\n") {
		if strings.Contains(l, "unchanged") || strings.Contains(l, "func ") {
			assert.NotContains(t, l, "│")
		}
	}
}

func TestTheUnifiedRowsShowNoHunkRangeEither(t *testing.T) {
	assert.NotContains(t, wide(t, 119).text(), "@@")
	assert.NotContains(t, wide(t, 120).text(), "@@")
}

func TestUOpensTheGoalOnlyWhenOpenedFromATask(t *testing.T) {
	d := diff.Store{}
	page := diffpage.New("t1", &d, tuitest.PlainTheme())
	_, cmd := page.Update(tuitest.Key('u'))
	assert.Nil(t, cmd)
	assert.Empty(t, page.ParentID())

	page = page.WithParent("g1")
	_, cmd = page.Update(tuitest.Key('u'))
	require.NotNil(t, cmd)
	assert.Equal(t, common.OpenMsg{Route: "goal", ID: "g1"}, cmd())
	assert.Equal(t, "g1", page.ParentID())
}

func TestTOpensTheTreeOverThePageBelow160AndEnterOpensTheFileUnderItsCursor(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	assert.NotContains(t, f.text(), "+29 −1", "the tree starts closed")
	f.send(key("t"))
	got := f.text()
	assert.Contains(t, got, "a.go")
	assert.Contains(t, got, "b.go")
	assert.NotContains(t, got, "keep")
	f.send(key("j"))
	f.send(key("enter"))
	got = f.text()
	assert.Contains(t, got, "b.go +29 -1")
	assert.Contains(t, got, "2 of 2")
	assert.NotContains(t, got, "+29 −1", "enter closes the list")
}

func TestTClosesTheListOverThePage(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(key("t"))
	f.send(key("t"))
	got := f.text()
	assert.Contains(t, got, "keep")
	assert.Contains(t, got, "1 of 2")
}

func TestFrom160ColumnsTheTreeIsAPaneBesideTheRowsOpenByDefault(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(common.FullscreenMsg{On: true})
	f.send(tea.WindowSizeMsg{Width: 160, Height: 12})
	got := f.text()
	assert.Contains(t, got, "+29 −1", "the tree shows the counts of b.go")
	assert.Contains(t, got, "keep")
	assert.NotContains(t, got, "1 of 2")
	f.send(key("j"))
	assert.Contains(t, f.text(), "old line", "j still moves the rows")
	f.send(key("enter"))
	f.send(key("j"))
	f.send(key("enter"))
	got = f.text()
	assert.Contains(t, got, "b.go +29 -1", "enter then j enter opens b.go from the tree")
	assert.Contains(t, got, "+29 −1", "the pane stays open")
	f.send(key("t"))
	got = f.text()
	assert.NotContains(t, got, "+29 −1")
	assert.Contains(t, got, "2 of 2")
	f.send(key("t"))
	assert.Contains(t, f.text(), "+29 −1")
}

func TestInFullscreenTabMovesTheKeysBetweenTheTreeAndTheRows(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tea.WindowSizeMsg{Width: 160, Height: 12})
	f.send(key("tab"))
	f.send(key("j"))
	assert.Contains(t, f.text(), "old line", "outside fullscreen tab does nothing and j moves the rows")
	f.send(common.FullscreenMsg{On: true})
	assert.Equal(t, "tab", f.page.Keys().ShortHelp()[0].Help().Key, "the key bar offers tab")
	f.send(key("tab"))
	f.send(key("j"))
	f.send(key("enter"))
	got := f.text()
	assert.Contains(t, got, "b.go +29 -1", "j and enter in the tree open b.go")
	f.send(key("j"))
	assert.Contains(t, f.text(), "b.go +29 -1", "enter handed the keys back to the rows")
	f.send(key("tab"))
	f.send(key("k"))
	f.send(key("down"))
	f.send(key("up"))
	f.send(key("enter"))
	assert.Contains(t, f.text(), "a.go +1 -1", "k, down, up and enter work in the tree")
	f.send(key("tab"))
	f.send(key("tab"))
	f.send(key("j"))
	assert.Contains(t, f.text(), "old line", "a second tab gives the keys back to the rows")
}

func TestBelow160ColumnsTheTreeStartsClosed(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(common.FullscreenMsg{On: true})
	f.send(tea.WindowSizeMsg{Width: 159, Height: 12})
	got := f.text()
	assert.NotContains(t, got, "+29 −1", "the tree is closed")
	assert.Regexp(t, "(?m)^ +2 -old line +  +2 \\+new line", got, "still side by side")
}

func TestEscInThePaneHandsTheKeysBackToTheRowsAndTheTreeStaysOpen(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(common.FullscreenMsg{On: true})
	f.send(tea.WindowSizeMsg{Width: 160, Height: 12})
	f.send(key("enter"))
	f.send(key("esc"))
	f.send(key("j"))
	got := f.text()
	assert.Contains(t, got, "old line", "j moves the rows")
	assert.Contains(t, got, "+29 −1", "the pane stays open")
	assert.Empty(t, f.sent, "esc did not leave the page")
}

func TestResizingPast160AppliesTheDefaultOfTheNewWidth(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(common.FullscreenMsg{On: true})
	f.send(key("t"))
	f.send(tea.WindowSizeMsg{Width: 170, Height: 12})
	assert.Contains(t, f.text(), "+29 −1", "the pane is open by default")
	f.send(key("t"))
	f.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	assert.NotContains(t, f.text(), "+29 −1", "the list is closed by default")
}

// overlay is the text of the real ? overlay for the page.
func overlay(f *frame) string {
	closeKey, quitKey := keymap.Bind("?", "close", "?", "esc"), keymap.Bind("q", "quit", "q")
	o, _ := help.New(f.page.Keys(), keymap.NoKeys, "", closeKey, quitKey).Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	return ansi.Strip(o.View(tuitest.PlainTheme()))
}

func TestTheOverlayListsTheChordsAndRetryOnce(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	got := overlay(f)
	for _, want := range []string{"]f", "[f", "]c", "[c"} {
		assert.Contains(t, got, want)
	}
	assert.Equal(t, 1, strings.Count(got, "retry"))
}

func TestTheOverlayOfAFailedLoadListsRetryOnceAndNoChords(t *testing.T) {
	fake := diffs(map[string]string{"utena": text})
	fake.ListErr = errors.New("server down")
	f := open(t, tuitest.PlainTheme(), fake)
	got := overlay(f)
	assert.Equal(t, 1, strings.Count(got, "retry"))
	assert.NotContains(t, got, "]f")
	assert.NotContains(t, got, "[f")
}

// TestTheKeyBarHasNoChordsAndStillShowsTheWayBack pins the whole bar: the chords are in the ? overlay only, and
// "t files" and "esc back" stay on the bar at every width where it fits (main's bar leaves out j, k and the scroll keys).
func TestTheKeyBarHasNoChordsAndStillShowsTheWayBack(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	for _, w := range []int{80, 100, 120, 160} {
		var kb keybar.Model
		kb, _ = kb.Update(tea.WindowSizeMsg{Width: w, Height: 1})
		got := strings.TrimRight(ansi.Strip(kb.View(tuitest.PlainTheme(), "", f.page.Keys())), " ")
		assert.Equal(t, "n next file   p previous file   t files   esc back", got, "%d columns", w)
	}
}
