package field_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var esc = tea.KeyPressMsg{Code: tea.KeyEscape}

// normal is a focused field of the kind holding text, in normal mode with the cursor at the start.
func normal(kind func(*theme.Theme, field.Options) field.Field, text string) field.Field {
	f := kind(tuitest.PlainTheme(), field.Options{Initial: text})
	f.Focus()
	f.Update(esc)
	typed(f, "kkkk0") // to the first line; k does nothing in an input
	return f
}

// keys types s as keys in the field.
func keys(f field.Field, s string) { typed(f, s) }

// result is what the field holds after typing s in normal mode on text, for both kinds.
func result(t *testing.T, text, s string) string {
	t.Helper()
	var got []string
	for _, kind := range kinds {
		f := normal(kind, text)
		keys(f, s)
		got = append(got, f.Value())
	}
	assert.Equal(t, got[0], got[1], "an input and an area agree on %q then %q", text, s)
	return got[0]
}

func TestAFieldStartsInInsertAndEscAndIChangeTheModeWhichIsShownNextToTheLabel(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Label: "Reason"})
		f.Focus()
		assert.False(t, f.Normal())
		assert.Contains(t, ansi.Strip(f.View()), "Reason  INSERT")
		typed(f, "ab")
		f.Update(esc)
		assert.True(t, f.Normal())
		assert.Contains(t, ansi.Strip(f.View()), "Reason  NORMAL")
		typed(f, "ic")
		assert.False(t, f.Normal())
		assert.Equal(t, "acb", f.Value(), "esc moved the cursor onto b, and i typed before it")
	}
}

func TestAnUnfocusedFieldShowsNoMode(t *testing.T) {
	for _, kind := range kinds {
		assert.Equal(t, "Reason", ansi.Strip(kind(tuitest.PlainTheme(), field.Options{Label: "Reason"}).View())[:6])
		assert.NotContains(t, ansi.Strip(kind(tuitest.PlainTheme(), field.Options{Label: "Reason"}).View()), "INSERT")
	}
}

func TestNormalModeKeysAreCommandsAndNeverText(t *testing.T) {
	assert.Equal(t, "abc", result(t, "abc", "zq "))
}

func TestTheEnterInsertCommands(t *testing.T) {
	assert.Equal(t, "Xabc", result(t, "abc", "iX"))
	assert.Equal(t, "aXbc", result(t, "abc", "aX"))
	assert.Equal(t, "abcX", result(t, "abc", "AX"))
	assert.Equal(t, "Xabc d", result(t, "abc d", "$IX"), "I goes to the start of the line")
	assert.Equal(t, "XYabc", result(t, "abc", "iXY"))
}

func TestTheMotions(t *testing.T) {
	assert.Equal(t, "aXbc", result(t, "abc", "liX"))
	assert.Equal(t, "abXc", result(t, "abc", "llliX"), "l stops on the last character")
	assert.Equal(t, "Xabc", result(t, "abc", "lhhiX"), "h stops at the start")
	assert.Equal(t, "abXc", result(t, "abc", "$iX"))
	assert.Equal(t, "Xabc", result(t, "abc", "$0iX"))
	assert.Equal(t, "foo Xbar baz", result(t, "foo bar baz", "wiX"))
	assert.Equal(t, "foo bar Xbaz", result(t, "foo bar baz", "wwiX"))
	assert.Equal(t, "foXo bar", result(t, "foo bar", "eiX"))
	assert.Equal(t, "foo baXr", result(t, "foo bar", "eeiX"))
	assert.Equal(t, "foo Xbar", result(t, "foo bar", "$biX"))
	assert.Equal(t, "Xfoo bar", result(t, "foo bar", "$bbiX"))
}

func TestPunctuationIsItsOwnWord(t *testing.T) {
	assert.Equal(t, "abX.c", result(t, "ab.c", "wiX"), "w from a word stops at the punctuation after it")
	assert.Equal(t, "ab.Xc", result(t, "ab.c", "wwiX"))
}

func TestXDeletesTheCharacterUnderTheCursorAndKeepsTheCursorOnTheLine(t *testing.T) {
	assert.Equal(t, "bc", result(t, "abc", "x"))
	assert.Equal(t, "ab", result(t, "abc", "$x"))
	assert.Equal(t, "a", result(t, "abc", "$xx"))
	assert.Equal(t, "", result(t, "a", "xx"))
	assert.Equal(t, "Xa", result(t, "ab", "$xiX"))
}

func TestDDeletesToTheEndOfTheLine(t *testing.T) {
	assert.Equal(t, "ab", result(t, "abcd", "llD"))
	assert.Equal(t, "", result(t, "abcd", "D"))
}

func TestCwChangesTheWordFromTheCursorAndStartsInsert(t *testing.T) {
	assert.Equal(t, "X bar", result(t, "foo bar", "cwX"))
	assert.Equal(t, "fX bar", result(t, "foo bar", "lcwX"))
	assert.Equal(t, "foo X", result(t, "foo bar", "wcwX"))
}

func TestCiwChangesTheWholeWordUnderTheCursor(t *testing.T) {
	assert.Equal(t, "foo X", result(t, "foo bar", "wlciwX"))
	assert.Equal(t, "X bar", result(t, "foo bar", "lciwX"))
}

func TestUUndoesEachChangeOneStepAtATime(t *testing.T) {
	assert.Equal(t, "abc", result(t, "abc", "xu"))
	assert.Equal(t, "bc", result(t, "abc", "xxu"))
	assert.Equal(t, "abc", result(t, "abc", "xxuu"))
	assert.Equal(t, "abc", result(t, "abc", "Du"))
	assert.Equal(t, "abc", result(t, "abc", "ddu"))
	assert.Equal(t, "abc", result(t, "abc", "uuu"), "nothing to undo")
}

func TestUUndoesAnInsertWholeAfterEsc(t *testing.T) {
	for _, kind := range kinds {
		f := normal(kind, "abc")
		typed(f, "AXYZ")
		f.Update(esc)
		assert.Equal(t, "abcXYZ", f.Value())
		typed(f, "u")
		assert.Equal(t, "abc", f.Value())
	}
}

func TestUUndoesACwInOneStep(t *testing.T) {
	for _, kind := range kinds {
		f := normal(kind, "foo bar")
		typed(f, "cwhello")
		f.Update(esc)
		assert.Equal(t, "hello bar", f.Value())
		typed(f, "u")
		assert.Equal(t, "foo bar", f.Value())
	}
}

func TestUUndoesTheTextTypedBeforeTheFirstEsc(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{})
		f.Focus()
		typed(f, "abc")
		f.Update(esc)
		typed(f, "u")
		assert.Equal(t, "", f.Value())
	}
}

func TestAnUnknownOperatorPairIsCancelledAndNothingChanges(t *testing.T) {
	assert.Equal(t, "abc", result(t, "abc", "dz"))
	assert.Equal(t, "abc", result(t, "abc", "cz"))
	assert.Equal(t, "bc", result(t, "abc", "dzx"))
}

func TestDdClearsASingleLineFieldAndDeletesTheLineInAnArea(t *testing.T) {
	assert.Equal(t, "", func() string {
		f := normal(kinds[0], "abc def")
		typed(f, "dd")
		return f.Value()
	}())
	a := normal(kinds[1], "one\ntwo\nthree")
	typed(a, "jdd")
	assert.Equal(t, "one\nthree", a.Value())
	typed(a, "jdd")
	assert.Equal(t, "one", a.Value())
	typed(a, "dd")
	assert.Equal(t, "", a.Value())
}

func TestInAnAreaJAndKMoveLinesKeepingTheColumnWhereTheLineIsLongEnough(t *testing.T) {
	a := normal(kinds[1], "abcd\nx\nabcd")
	typed(a, "lljiX")
	assert.Equal(t, "abcd\nXx\nabcd", a.Value(), "j onto a shorter line stops at its end")
	a.Update(esc)
	typed(a, "jiY")
	assert.Equal(t, "abcd\nXx\nYabcd", a.Value(), "the column is not remembered: 0 after the short line")
	b := normal(kinds[1], "ab\ncd")
	typed(b, "jkiX")
	assert.Equal(t, "Xab\ncd", b.Value())
}

func TestInAnInputJAndKDoNothing(t *testing.T) {
	assert.Equal(t, "Xabc", result(t, "abc", "jkiX"))
}

func TestOAndOOpenALineInAnAreaAndDoNothingInAnInput(t *testing.T) {
	a := normal(kinds[1], "one\ntwo")
	typed(a, "ox")
	assert.Equal(t, "one\nx\ntwo", a.Value())
	b := normal(kinds[1], "one\ntwo")
	typed(b, "Ox")
	assert.Equal(t, "x\none\ntwo", b.Value())
	i := normal(kinds[0], "one")
	typed(i, "o")
	assert.Equal(t, "one", i.Value())
	assert.True(t, i.Normal())
}

func TestEditsInTheMiddleLineOfAnAreaKeepTheOtherLines(t *testing.T) {
	a := normal(kinds[1], "one two\nthree four\nfive")
	typed(a, "jwcwX")
	assert.Equal(t, "one two\nthree X\nfive", a.Value())
	a.Update(esc)
	typed(a, "D")
	assert.Equal(t, "one two\nthree \nfive", a.Value())
	typed(a, "u")
	assert.Equal(t, "one two\nthree X\nfive", a.Value())
}

func TestSetNormalPutsAFieldInTheModeAFormCarries(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Initial: "ab"})
		f.Focus()
		f.SetNormal(true)
		assert.True(t, f.Normal())
		typed(f, "x")
		assert.Equal(t, "a", f.Value(), "the cursor was clamped onto b")
		f.SetNormal(false)
		assert.False(t, f.Normal())
	}
}

func TestAChoiceIsAlwaysNormalSoTheFormKeysApply(t *testing.T) {
	f := field.NewChoice(tuitest.PlainTheme(), field.Options{}, []string{"a"})
	assert.True(t, f.Normal())
	assert.NotContains(t, ansi.Strip(f.View()), "NORMAL")
}

// cursorAt types s in normal mode, then inserts a | at the cursor, and returns the text.
func cursorAt(t *testing.T, f field.Field, s string) string {
	t.Helper()
	typed(f, s)
	f.Update(tuitest.Key('i'))
	typed(f, "|")
	return f.Value()
}

func TestWBAndEMoveByWhitespaceSeparatedWordsWhereWBAndEStopAtPunctuation(t *testing.T) {
	const text = "foo.bar  baz-qux x"
	for _, c := range []struct{ keys, want string }{
		{"w", "foo|.bar  baz-qux x"},
		{"W", "foo.bar  |baz-qux x"},
		{"WW", "foo.bar  baz-qux |x"},
		{"E", "foo.ba|r  baz-qux x"},
		{"EE", "foo.bar  baz-qu|x x"},
		{"$B", "foo.bar  |baz-qux x"},
		{"$BB", "|foo.bar  baz-qux x"},
	} {
		assert.Equal(t, c.want, cursorAt(t, normal(kinds[1], text), c.keys), c.keys)
	}
}

func TestGGAndGGoToTheFirstAndTheLastLineOfAnArea(t *testing.T) {
	a := normal(kinds[1], "one\ntwo\nthree")
	assert.Equal(t, "one\ntwo\n|three", cursorAt(t, a, "G"))
	a.Update(esc)
	assert.Equal(t, "|one\ntwo\n|three", cursorAt(t, a, "gg"))
}

func TestEveryMotionWorksOnWrappedLinesAndOnATextTallerThanTheArea(t *testing.T) {
	const text = "aaa bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"
	for _, c := range []struct{ keys, want string }{
		{"0", "|aaa bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"$", "aaa bbb ccc ddd eee ff|f\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"lll", "aaa| bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"www", "aaa bbb ccc |ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"$b", "aaa bbb ccc ddd eee |fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"eee", "aaa bbb cc|c ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"j", "aaa bbb |ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"jj$", "aaa bbb ccc ddd eee ff|f\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"jjj", "aaa bbb ccc ddd eee fff\n|l1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"jjjjjjjjjj", "aaa bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\n|l6"},
		{"G", "aaa bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\n|l6"},
		{"Gkk", "aaa bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\n|l4\nl5\nl6"},
		{"Ggg", "|aaa bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\nl4\nl5\nl6"},
		{"jjjjjjjw", "aaa bbb ccc ddd eee fff\nl1\nl2 xxx yyy zzz www\nl3\n|l4\nl5\nl6"},
	} {
		a := field.NewArea(tuitest.PlainTheme(), field.Options{Initial: text})
		a.SetWidth(12)
		a.SetRows(3)
		a.Focus()
		a.Update(esc)
		typed(a, "gg0")
		assert.Equal(t, c.want, cursorAt(t, a, c.keys), c.keys)
	}
}

func TestJAndKMoveByDisplayedRowsAndAtEdgeIsTheFirstAndLastRowOfOneLongWrappedLine(t *testing.T) {
	a := field.NewArea(tuitest.PlainTheme(), field.Options{Initial: "aaa bbb ccc ddd eee fff ggg hhh"})
	a.SetWidth(12) // wraps to rows of "aaa bbb " "ccc ddd " "eee fff " "ggg hhh"
	a.Focus()
	a.Update(esc)
	typed(a, "0")
	assert.True(t, a.AtEdge(false), "the first row")
	assert.False(t, a.AtEdge(true), "more rows below")
	typed(a, "j")
	assert.Equal(t, "aaa bbb |ccc ddd eee fff ggg hhh", cursorAt(t, a, ""), "j goes down one row, in the same line")
	a.Update(esc)
	assert.False(t, a.AtEdge(false))
	assert.False(t, a.AtEdge(true))
	typed(a, "jj")
	assert.True(t, a.AtEdge(true), "the last row")
	assert.False(t, a.AtEdge(false))
	typed(a, "k")
	assert.False(t, a.AtEdge(true), "k goes back up a row")
}

func TestAtEdgeIsTrueOnTheFirstLineForKAndTheLastForJ(t *testing.T) {
	a := normal(kinds[1], "a\nb\nc")
	assert.True(t, a.AtEdge(false))
	assert.False(t, a.AtEdge(true))
	typed(a, "j")
	assert.False(t, a.AtEdge(false))
	assert.False(t, a.AtEdge(true))
	typed(a, "j")
	assert.True(t, a.AtEdge(true))
	assert.True(t, normal(kinds[0], "a").AtEdge(true))
}
