package readerpage_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// spec is markdown whose rendered rows do not line up with its source lines: a heading, a paragraph written over
// three lines that reads as one, a list and a fenced block.
const spec = "# Title\n" + // 1
	"\n" + // 2
	"first line of the\n" + // 3
	"paragraph goes on\n" + // 4
	"and ends here\n" + // 5
	"\n" + // 6
	"- one\n" + // 7
	"- two\n" + // 8
	"\n" + // 9
	"```\n" + // 10
	"code a\n" + // 11
	"code b\n" + // 12
	"```\n" // 13

func onFile(c api.Comment, name string) api.Comment {
	c.Artifact = name
	return c
}

func rowsWith(r *reader, s string) []string {
	var out []string
	for _, l := range strings.Split(r.text(), "\n") {
		if strings.Contains(l, s) {
			out = append(out, l)
		}
	}
	return out
}

func TestReadingModeShowsTheRenderedTextWithSourceLineNumbers(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "spec.md", tuitest.Version{Name: "spec.md", Body: spec})
	got := r.text()
	assert.Contains(t, got, " 1  # Title")
	assert.Contains(t, got, " 7  • one", "a list item is on its own source line")
	assert.Contains(t, got, " 8  • two")
	assert.Contains(t, got, "11    code a", "code lines keep their own numbers")
	assert.Contains(t, got, "code a")
	assert.NotContains(t, got, "- one")
	assert.NotContains(t, got, "```")
}

func TestAParagraphThatCannotBeMatchedLineForLineShowsTheNumberOfItsFirstSourceLine(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "spec.md", tuitest.Version{Name: "spec.md", Body: spec})
	rows := rowsWith(r, "paragraph goes on")
	require.Len(t, rows, 1, "the paragraph is wrapped to the column, not by the source")
	assert.Contains(t, rows[0], " 3  first line of the paragraph goes on")
	assert.Empty(t, rowsWith(r, " 4  "), "no number for the lines it swallowed")
}

func TestAWrappedParagraphIsNotMatchedLineForLineEvenWhenTheCountsAgree(t *testing.T) {
	body := "alpha beta gamma delta epsilon zeta eta\ntheta iota kappa lambda mu nu xi omicron\npi rho sigma tau upsilon phi chi psi omega\n"
	r, _, _ := openWith(t, 60, nil, "p.md", tuitest.Version{Name: "p.md", Body: body})
	got := r.text()
	assert.Contains(t, got, " 1  alpha beta gamma")
	assert.Empty(t, rowsWith(r, " 2  "), "three lines that wrap to three rows are still one paragraph")
	assert.Empty(t, rowsWith(r, " 3  "))
}

func TestVSelectsALineOfTheRenderedViewAndCCommentsOnItsSourceLine(t *testing.T) {
	r, _, fc := openWith(t, 60, nil, "spec.md", tuitest.Version{Name: "spec.md", Body: spec})
	r.send(tuitest.Key('v'))
	assert.Contains(t, r.text(), "▌  1  # Title")
	r.keys(tuitest.Key('j'), tuitest.Key('j'))
	assert.Contains(t, r.text(), "▌  7  • one", "j moves by what is drawn: the paragraph is one stop")
	r.keys(tuitest.Key('c'))
	r.keys(append(typed("why"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 spec.md 1 7-7 why")
}

func TestARangeOverAParagraphCommentsOnAllItsSourceLines(t *testing.T) {
	r, _, fc := openWith(t, 60, nil, "spec.md", tuitest.Version{Name: "spec.md", Body: spec})
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('c'))
	r.keys(append(typed("x"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 spec.md 1 3-7 x", "from the paragraph's first line to the list's")
}

func TestVStartsAtTheFirstLineOnScreen(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		b.WriteString("para\n\n")
	}
	r, _, fc := openWith(t, 60, nil, "long.md", tuitest.Version{Name: "long.md", Body: b.String()})
	r.keys(tea.KeyPressMsg{Code: tea.KeyPgDown}, tuitest.Key('v'), tuitest.Key('c'))
	r.keys(append(typed("x"), enter())...)
	calls := strings.Join(fc.Calls(), "\n")
	assert.NotContains(t, calls, "add t1 long.md 1 1-1", "not the top of the file")
	assert.Contains(t, calls, "add t1 long.md 1 ")
}

func TestACommentedLineHasABarInReadingModeAndTheThreadSitsUnderIt(t *testing.T) {
	r, _, _ := build(t, tuitest.PlainTheme(), 60, 30, []api.Comment{onFile(thread(1, 7, 8, "which one?"), "spec.md")}, "spec.md", tuitest.Version{Name: "spec.md", Body: spec})
	got := r.text()
	assert.Contains(t, got, "▌  7  • one")
	assert.Contains(t, got, "▌  8  • two")
	assert.Contains(t, got, "which one?")
	assert.NotContains(t, got, "▌  3", "no bar on lines without comments")
}

func TestAChangedLineKeepsItsPlusBesideTheBar(t *testing.T) {
	r, _, _ := openWith(t, 60, []api.Comment{{Number: 1, Artifact: "a.txt", Author: "ann", Body: "hm", Version: 2, LineFrom: 1, LineTo: 1, Sent: true}}, "a.txt",
		tuitest.Version{Name: "a.txt", Body: "old\nsame"}, tuitest.Version{Name: "a.txt", Body: "new\nsame"})
	assert.Contains(t, r.text(), "▌+1  new")
	assert.Contains(t, r.text(), "  2  same")
}

func TestAListItemKeepsItsOwnSourceLineWhenAnotherWrapsAndABlankLineSitsBetween(t *testing.T) {
	body := "- item one is long enough to wrap around here and then some more words go on and on\n- two\n\n- three\n- four\n"
	r, _, fc := openWith(t, 60, nil, "l.md", tuitest.Version{Name: "l.md", Body: body})
	rows := rowsWith(r, "two")
	require.Len(t, rows, 1)
	assert.Contains(t, rows[0], "2  • two", "the blank line 3 is not its number")
	assert.Contains(t, strings.Join(rowsWith(r, "three"), ""), "4  • three")
	assert.Contains(t, strings.Join(rowsWith(r, "four"), ""), "5  • four")
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('c'))
	r.keys(append(typed("x"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 l.md 1 2-2 x")
}

func TestATableWhoseRowCountEqualsItsLineCountIsNotMatchedRowForRow(t *testing.T) {
	body := "| a | b |\n|---|---|\n| x | y |\n| z | w |\n"
	r, _, _ := openWith(t, 60, nil, "t.md", tuitest.Version{Name: "t.md", Body: body})
	got := r.text()
	assert.Contains(t, got, " 1  ")
	for _, n := range []string{" 2  ", " 3  ", " 4  "} {
		assert.NotContains(t, got, n, "a table is one stop")
	}
}
