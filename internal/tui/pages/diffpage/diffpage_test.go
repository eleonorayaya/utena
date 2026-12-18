package diffpage_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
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
		default:
			f.sent = append(f.sent, out)
		}
	}
}

func (f *frame) text() string { return ansi.Strip(f.page.View()) }

func open(t *testing.T, th *theme.Theme, fake *tuitest.FakeArtifacts) *frame {
	d := diff.New(fake)
	f := &frame{t: t, d: &d, page: diffpage.New("t1", &d, th)}
	f.send(tea.WindowSizeMsg{Width: 40, Height: 12})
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

func TestOpeningTheDiffListsTheFilesAndShowsTheFirstOnesHunks(t *testing.T) {
	fake := diffs(map[string]string{"utena": text})
	f := open(t, tuitest.PlainTheme(), fake)
	assert.Equal(t, []string{"list t1", "read t1 diff-utena 1"}, fake.Calls())
	got := f.text()
	assert.Contains(t, got, "▸ a.go")
	assert.Contains(t, got, "  b.go")
	assert.Contains(t, got, "@@ -1,2 +1,2 @@")
	assert.Contains(t, got, "   1    1  keep")
	assert.Contains(t, got, "   2      -old line")
	assert.Contains(t, got, "        2 +new line")
	assert.NotContains(t, got, "+LAST")
}

func TestAddedAndRemovedLinesAreDrawnInTheirRoles(t *testing.T) {
	th := tuitest.Theme()
	f := open(t, th, diffs(map[string]string{"utena": text}))
	view := f.page.View()
	assert.Contains(t, view, th.Fg(theme.RoleAdded).Render("+new line"))
	assert.Contains(t, view, th.Fg(theme.RoleRemoved).Render("-old line"))
	assert.Contains(t, view, th.Fg(theme.RoleText).Render(" keep"))
}

func TestNAndPMoveBetweenFilesAndStopAtTheEnds(t *testing.T) {
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": text}))
	f.send(tuitest.Key('p'))
	assert.Contains(t, f.text(), "▸ a.go")
	f.send(tuitest.Key('n'))
	got := f.text()
	assert.Contains(t, got, "▸ b.go")
	assert.Contains(t, got, "@@ -1 +1,30 @@")
	assert.NotContains(t, got, "old line")
	f.send(tuitest.Key('n'))
	assert.Contains(t, f.text(), "▸ b.go")
	f.send(tuitest.Key('p'))
	assert.Contains(t, f.text(), "▸ a.go")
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
	assert.NotContains(t, got, "@@ -1 +1,30 @@")
	f.send(tuitest.Key('p'))
	f.send(tuitest.Key('n'))
	assert.Contains(t, f.text(), "@@ -1 +1,30 @@", "a file opens at its top")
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
	assert.Contains(t, got, "▸ a.go")
	assert.Equal(t, []string{"list t1", "list t1", "read t1 diff-utena 1"}, fake.Calls())
}

func TestARefreshThatFailsKeepsTheFilesBelowTheError(t *testing.T) {
	fake := diffs(map[string]string{"utena": text})
	f := open(t, tuitest.PlainTheme(), fake)
	fake.ListErr = errors.New("blip")
	f.send(tuitest.Key('r'))
	got := f.text()
	assert.Contains(t, got, "Diff failed (r to retry): blip")
	assert.Contains(t, got, "▸ a.go")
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
	when := at.Local().Format("2006-01-02 15:04")
	assert.Regexp(t, "(?s)docs: as of work done, version 1, "+when+".*▸ readme.*utena: as of work done, version 1.*  a.go.*  b.go", got)
	f.send(tuitest.Key('n'))
	assert.Contains(t, f.text(), "▸ a.go", "the next file is the next repo's first")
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

func TestALongListScrollsWithTheSelection(t *testing.T) {
	var b strings.Builder
	for _, n := range []string{"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8"} {
		b.WriteString("--- a/" + n + "\n+++ b/" + n + "\n@@ -1 +1 @@\n-a\n+b\n")
	}
	f := open(t, tuitest.PlainTheme(), diffs(map[string]string{"utena": b.String()}))
	assert.NotContains(t, f.text(), "f8")
	for range 7 {
		f.send(tuitest.Key('n'))
	}
	got := f.text()
	assert.Contains(t, got, "▸ f8")
	assert.NotContains(t, got, "f1\n")
}
