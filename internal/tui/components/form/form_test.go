package form_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func enter() tea.Msg   { return tea.KeyPressMsg{Code: tea.KeyEnter} }
func ctrlS() tea.Msg   { return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl} }
func tab() tea.Msg     { return tea.KeyPressMsg{Code: tea.KeyTab} }
func backTab() tea.Msg { return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift} }
func escape() tea.Msg  { return tuitest.Key(tea.KeyEscape) }

func text(name string, o field.Options) field.Field {
	o.Name = name
	return field.NewInput(tuitest.PlainTheme(), o)
}

func area(name string) field.Field {
	return field.NewArea(tuitest.PlainTheme(), field.Options{Name: name})
}

func typed(s string) []tea.Msg {
	var msgs []tea.Msg
	for _, r := range s {
		msgs = append(msgs, tuitest.Key(r))
	}
	return msgs
}

// send sends the messages to the form and returns what the last one asked for.
func send(f *form.Model, msgs ...tea.Msg) tea.Msg {
	var cmd tea.Cmd
	for _, m := range msgs {
		cmd = f.Update(m)
	}
	if cmd == nil {
		return nil
	}
	return cmd()
}

func TestEnterSendsTheValuesByFieldNameWithTheTag(t *testing.T) {
	f := form.New("t1", text("reason", field.Options{Initial: "ab"}))
	got := send(f, append(typed("c"), enter())...)
	assert.Equal(t, form.Submitted{Tag: "t1", Values: map[string]string{"reason": "abc"}}, got)
}

func TestEscCancelsWithTheTag(t *testing.T) {
	assert.Equal(t, form.Cancelled{Tag: "t1"}, send(form.New("t1", text("a", field.Options{})), escape(), escape()))
}

func TestTabMovesFocusBetweenFieldsAndShiftTabBack(t *testing.T) {
	f := form.New("t", text("a", field.Options{}), area("b"), text("c", field.Options{}))
	send(f, typed("1")...)
	send(f, tab())
	send(f, typed("2")...)
	send(f, tab(), tab()) // past the last field: round to the first
	send(f, typed("3")...)
	send(f, backTab()) // the first field back to the last
	send(f, typed("4")...)
	got := send(f, ctrlS())
	assert.Equal(t, form.Submitted{Tag: "t", Values: map[string]string{"a": "13", "b": "2", "c": "4"}}, got)
	send(f, backTab())
	send(f, typed("5")...)
	assert.Equal(t, form.Submitted{Tag: "t", Values: map[string]string{"a": "13", "b": "25", "c": "4"}}, send(f, ctrlS()))
}

func TestEnterSendsFromAMultilineFieldAndShiftOrAltEnterAreANewline(t *testing.T) {
	shiftEnter := tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
	altEnter := tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}
	f := form.New("t", area("a"))
	assert.Nil(t, send(f, append(typed("a"), shiftEnter)...))
	assert.Nil(t, send(f, append(typed("b"), altEnter)...))
	got := send(f, append(typed("c"), enter())...)
	assert.Equal(t, form.Submitted{Tag: "t", Values: map[string]string{"a": "a\nb\nc"}}, got)
}

func TestCtrlSStillSends(t *testing.T) {
	assert.Equal(t, form.Submitted{Tag: "t", Values: map[string]string{"a": "x"}}, send(form.New("t", area("a")), tuitest.Key('x'), ctrlS()))
}

func TestAFormWithARefusedFieldStaysOpenAndFocusesTheFirstRefused(t *testing.T) {
	refuse := func(v string) error {
		if v == "" {
			return errors.New("needed")
		}
		return nil
	}
	f := form.New("t", text("a", field.Options{Initial: "x"}), text("b", field.Options{Validate: refuse}), text("c", field.Options{Validate: refuse}))
	assert.Nil(t, send(f, enter()))
	assert.Equal(t, 2, strings.Count(ansi.Strip(f.View()), "needed"), "each refused field shows its reason")
	got := send(f, append(typed("y"), tab(), enter())...)
	assert.Nil(t, got, "c is still empty")
	got = send(f, append(typed("z"), enter())...)
	assert.Equal(t, form.Submitted{Tag: "t", Values: map[string]string{"a": "x", "b": "y", "c": "z"}}, got)
}

func TestAPasteReachesTheFocusedField(t *testing.T) {
	f := form.New("t", text("a", field.Options{}))
	f.Update(tea.PasteMsg{Content: "pasted"})
	assert.Contains(t, ansi.Strip(f.View()), "pasted")
}

func TestTheSizeSetsTheWidthOfEveryField(t *testing.T) {
	f := form.New("t", text("a", field.Options{}), text("b", field.Options{}))
	f.Update(tea.WindowSizeMsg{Width: 20, Height: 10})
	send(f, typed(strings.Repeat("x", 100))...)
	send(f, tab())
	send(f, typed(strings.Repeat("y", 100))...)
	for _, line := range strings.Split(ansi.Strip(f.View()), "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 20)
	}
}

func TestKeysAreSendTabAndCancel(t *testing.T) {
	keys := func(f *form.Model) (out []string) {
		for _, b := range f.Keys().ShortHelp() {
			out = append(out, b.Help().Key)
		}
		return out
	}
	one := form.New("t", text("a", field.Options{}))
	many := form.New("t", area("a"), text("b", field.Options{}))
	assert.Equal(t, []string{"enter", "esc"}, keys(one))
	assert.Equal(t, []string{"enter", "shift+enter", "tab", "esc"}, keys(many))
	send(many, tab())
	assert.Equal(t, []string{"enter", "tab", "esc"}, keys(many))
}

func TestTheStateAndTheValuesAreReadableWithoutRunningTheCommand(t *testing.T) {
	f := form.New("t", text("a", field.Options{}))
	assert.Equal(t, form.Editing, f.State())
	assert.Nil(t, f.Values())
	f.Update(tuitest.Key('x'))
	assert.NotNil(t, f.Update(enter()))
	assert.Equal(t, form.Sent, f.State())
	assert.Equal(t, map[string]string{"a": "x"}, f.Values())

	g := form.New("t", text("a", field.Options{}))
	g.Update(escape())
	g.Update(escape())
	assert.Equal(t, form.Closed, g.State())
	assert.Nil(t, g.Values())
}

func TestAFormIsFocusedUntilItSendsOrCancels(t *testing.T) {
	var none *form.Model
	assert.False(t, none.Focused())

	f := form.New("t", text("a", field.Options{}))
	assert.True(t, f.Focused())
	send(f, typed("x")...)
	assert.True(t, f.Focused())
	send(f, enter())
	assert.False(t, f.Focused())

	g := form.New("t", text("a", field.Options{}))
	send(g, escape(), escape())
	assert.False(t, g.Focused())

	h := form.New("t", text("a", field.Options{Validate: func(string) error { return errors.New("no") }}))
	send(h, enter())
	assert.True(t, h.Focused(), "a refused send leaves the form open")
}

func ctrlJ() tea.Msg { return tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl} }
func ctrlK() tea.Msg { return tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl} }

func TestEscInInsertModeLeavesItAndOnlyEscInNormalModeCancels(t *testing.T) {
	f := form.New("t", text("a", field.Options{}))
	assert.Nil(t, f.Update(escape()))
	assert.True(t, f.Focused())
	assert.Contains(t, ansi.Strip(f.View()), "NORMAL")
	assert.Equal(t, form.Cancelled{Tag: "t"}, send(f, escape()))
}

func TestEnterSendsFromNormalModeToo(t *testing.T) {
	f := form.New("t", text("a", field.Options{Initial: "x"}))
	got := send(f, escape(), enter())
	assert.Equal(t, form.Submitted{Tag: "t", Values: map[string]string{"a": "x"}}, got)
}

func TestInNormalModeJAndKMoveBetweenSingleLineFieldsAndTheModeComesAlong(t *testing.T) {
	f := form.New("t", text("a", field.Options{Initial: "1"}), text("b", field.Options{Initial: "2"}), text("c", field.Options{Initial: "3"}))
	send(f, escape(), tuitest.Key('j'))
	assert.Contains(t, ansi.Strip(f.View()), "NORMAL", "the field arrived at is in normal mode")
	send(f, tuitest.Key('x'))
	send(f, tuitest.Key('j'), tuitest.Key('j')) // c, then round to a
	send(f, tuitest.Key('x'))
	send(f, tuitest.Key('k')) // c
	send(f, tuitest.Key('x'))
	got := send(f, enter()).(form.Submitted)
	assert.Equal(t, map[string]string{"a": "", "b": "", "c": ""}, got.Values)
}

func TestInInsertModeJAndKAreTextAndTabStillMovesTheFocus(t *testing.T) {
	f := form.New("t", text("a", field.Options{}), text("b", field.Options{}))
	send(f, typed("jk")...)
	send(f, tab())
	send(f, typed("z")...)
	got := send(f, enter()).(form.Submitted)
	assert.Equal(t, map[string]string{"a": "jk", "b": "z"}, got.Values)
}

func TestInAnAreaJAndKMoveLinesAndCtrlJAndCtrlKMoveFields(t *testing.T) {
	f := form.New("t", text("a", field.Options{Initial: "x"}), area("b"))
	send(f, tab())
	send(f, typed("one")...)
	send(f, escape())
	send(f, tuitest.Key('k')) // a line move: the focus stays in the area
	send(f, ctrlK())
	send(f, tuitest.Key('x'))
	send(f, ctrlJ())
	send(f, tuitest.Key('x'))
	got := send(f, enter()).(form.Submitted)
	assert.Equal(t, map[string]string{"a": "", "b": "on"}, got.Values)
}

func TestTabMovesBetweenFieldsFromAnAreaInNormalMode(t *testing.T) {
	f := form.New("t", area("a"), text("b", field.Options{}))
	send(f, escape(), tab())
	send(f, typed("z")...)
	got := send(f, enter()).(form.Submitted)
	assert.Equal(t, "z", got.Values["b"])
}

func TestAChoiceTakesJAndKAsFieldMovesAndEscCancels(t *testing.T) {
	c := field.NewChoice(tuitest.PlainTheme(), field.Options{Name: "c"}, []string{"x", "y"})
	f := form.New("t", c, text("b", field.Options{}))
	send(f, tuitest.Key('j'))
	assert.Contains(t, ansi.Strip(f.View()), "NORMAL", "a choice is in normal mode, which the next field takes on j")
	assert.Equal(t, form.Cancelled{Tag: "t"}, send(form.New("t", c), escape()))
}

// lines is n numbered lines of text.
func lines(n int) string {
	var l []string
	for i := 1; i <= n; i++ {
		l = append(l, "line "+string(rune('a'+i%26))+strings.Repeat("x", i))
	}
	return strings.Join(l, "\n")
}

func grown(initial string, h int, others ...field.Field) (*form.Model, string) {
	a := field.NewArea(tuitest.PlainTheme(), field.Options{Name: "a", Label: "A", Initial: initial})
	f := form.New(nil, append([]field.Field{a}, others...)...)
	f.Update(tea.WindowSizeMsg{Width: 40, Height: h})
	return f, ansi.Strip(f.View())
}

func TestAnAreaShowsAllItsLinesWhenTheFormHasRoom(t *testing.T) {
	_, v := grown(lines(10), 30)
	assert.Equal(t, 11, strings.Count(v, "\n")+1) // the label and ten lines
	assert.Contains(t, v, "line "+string(rune('a'+10))+strings.Repeat("x", 10))
}

func TestAnAreaStopsGrowingAtTheHeightOfTheFormAndScrollsPastIt(t *testing.T) {
	f, v := grown(lines(10), 6)
	assert.Equal(t, 6, strings.Count(v, "\n")+1)
	assert.NotContains(t, v, strings.Repeat("x", 10)+"\n")
	// Typing more does not make it taller.
	send(f, tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	assert.Equal(t, 6, strings.Count(f.View(), "\n")+1)
}

func TestAnAreaHasAFloorOfThreeLinesWhateverTheHeight(t *testing.T) {
	_, v := grown("a", 1)
	assert.Equal(t, 4, strings.Count(v, "\n")+1)
}

func TestAnAreaShrinksAsTextIsDeleted(t *testing.T) {
	f, v := grown("a\nb\nc\nd\ne", 30)
	assert.Equal(t, 6, strings.Count(v, "\n")+1)
	send(f, tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Equal(t, 4, strings.Count(f.View(), "\n")+1) // the floor
}

func TestTwoAreasShareWhatIsLeftAndTheFocusedOneTakesItFirst(t *testing.T) {
	b := field.NewArea(tuitest.PlainTheme(), field.Options{Name: "b", Label: "B", Initial: lines(10)})
	f, _ := grown(lines(10), 14, b)
	// Chrome: two labels and a blank line is 3, so 11 lines of value; floors are 3 each, 5 are free.
	v := ansi.Strip(f.View())
	assert.Equal(t, 14, strings.Count(v, "\n")+1)
	parts := strings.Split(v, "\n\n")
	assert.Equal(t, 9, strings.Count(parts[0], "\n")+1) // A: label and 8 lines
	assert.Equal(t, 4, strings.Count(parts[1], "\n")+1) // B keeps its floor: label and 3 lines
	send(f, tab())
	parts = strings.Split(ansi.Strip(f.View()), "\n\n")
	assert.Equal(t, 4, strings.Count(parts[0], "\n")+1)
	assert.Equal(t, 9, strings.Count(parts[1], "\n")+1)
}

func TestJAndKInAnAreaMoveBetweenLinesAndAtItsFirstAndLastLineMoveToTheNextAndPreviousField(t *testing.T) {
	a := field.NewArea(tuitest.PlainTheme(), field.Options{Name: "a", Initial: "one\ntwo"})
	f := form.New("t", text("before", field.Options{}), a, text("after", field.Options{}))
	send(f, tab(), escape())
	send(f, typed("gg0jiX")...)
	assert.Equal(t, "one\nXtwo", a.Value(), "j stays inside the area while there is a line below")
	send(f, escape())
	send(f, typed("jiY")...)
	send(f, escape())
	send(f, typed("kkkiZ")...)
	assert.Equal(t, "one\nXtwo", a.Value(), "k from the field after enters the area, and k on its first line leaves it")
	got := valuesOf(send(f, enter())).Values
	assert.Equal(t, map[string]string{"before": "Z", "a": "one\nXtwo", "after": "Y"}, got)
}

func TestGGAndGAndTheEdgeJInAGrownAreaWithWrappedLinesReachTheFirstLastLineAndTheNextField(t *testing.T) {
	long := strings.Repeat("word ", 20) // wraps at the form's width
	a := field.NewArea(tuitest.PlainTheme(), field.Options{Name: "a", Label: "A", Initial: long + "\nmid\n" + long})
	after := text("after", field.Options{})
	f := form.New("t", a, after)
	f.Update(tea.WindowSizeMsg{Width: 40, Height: 8})
	send(f, escape())
	send(f, typed("GiX")...)
	send(f, escape())
	send(f, typed("ggiY")...)
	send(f, escape())
	assert.Equal(t, "Y"+long+"\nmid\nX"+long, a.Value(), "G is the last logical line and gg the first, wrapped or not")
	for range 20 { // j moves by displayed rows, so go down to the last one
		if a.AtEdge(true) {
			break
		}
		send(f, typed("j")...)
	}
	require.True(t, a.AtEdge(true), "j reaches the last displayed row")
	send(f, typed("jiQ")...)
	got := valuesOf(send(f, enter()))
	assert.Equal(t, "Q", got.Values["after"], "j on the last line goes to the next field")
}

func TestKOnTheFirstDisplayedRowOfAWrappedLineGoesToThePreviousFieldAndJAndKInsideStayInTheArea(t *testing.T) {
	a := field.NewArea(tuitest.PlainTheme(), field.Options{Name: "a", Label: "A", Initial: strings.Repeat("word ", 40)}) // one logical line, several rows
	f := form.New("t", text("before", field.Options{}), a)
	f.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	send(f, tab(), escape(), tuitest.Key('g'), tuitest.Key('g'), tuitest.Key('0'))
	require.True(t, a.AtEdge(false), "the cursor starts on the first row")
	require.False(t, a.AtEdge(true), "and the line has more rows")
	send(f, typed("jk")...) // down a row and back, still in the area
	send(f, typed("iX")...)
	assert.True(t, strings.HasPrefix(a.Value(), "X"), "j then k stay in the area, back on the first row: %q", a.Value())
	send(f, escape(), tuitest.Key('k'), tuitest.Key('i'), tuitest.Key('Z'))
	assert.Equal(t, "Z", valuesOf(send(f, enter())).Values["before"], "k on the first row goes to the previous field")
}

func valuesOf(m tea.Msg) form.Submitted { s, _ := m.(form.Submitted); return s }

func TestAYankInOneFieldPastesInAnother(t *testing.T) {
	a, b := area("a"), text("b", field.Options{})
	f := form.New(nil, a, b)
	send(f, typed("abc")...)
	send(f, escape())
	send(f, typed("0vly")...)
	send(f, tab())
	send(f, typed("p")...) // the second field is in insert mode: p is text
	assert.Equal(t, "p", b.Value())
	send(f, escape())
	send(f, typed("p")...)
	assert.Equal(t, "pab", b.Value(), "the register is the form's, not the first field's")
}

func TestJKAndEscStayWithTheFieldWhileASelectionIsOpen(t *testing.T) {
	a := area("a")
	f := form.New(nil, a, text("b", field.Options{}))
	send(f, typed("one")...)
	send(f, tuitest.Key(rune(tea.KeyEnter)))
	send(f, escape())
	send(f, typed("0v")...)
	assert.False(t, a.Normal())
	assert.Contains(t, ansi.Strip(f.View()), "VISUAL")
	send(f, typed("jjjj")...) // past the last row: in normal mode this would leave the field
	assert.Contains(t, ansi.Strip(f.View()), "VISUAL", "j did not move to the next field")
	send(f, typed("kkkkkk")...)
	assert.Contains(t, ansi.Strip(f.View()), "VISUAL", "k did not move to the previous field")
	cmd := f.Update(escape())
	assert.Nil(t, cmd, "esc leaves the selection and does not cancel the form")
	assert.Contains(t, ansi.Strip(f.View()), "NORMAL")
	assert.IsType(t, form.Cancelled{}, send(f, escape()), "the next esc cancels")
}

func TestASelectionLongerThanTheFormsHeightIsHighlightedInTheRowsShown(t *testing.T) {
	var lines []string
	for i := range 30 {
		lines = append(lines, fmt.Sprintf("row%02d", i))
	}
	f := form.New(nil, field.NewArea(tuitest.PlainTheme(), field.Options{Name: "a", Initial: strings.Join(lines, "\n")}))
	f.Update(tea.WindowSizeMsg{Width: 40, Height: 12})
	send(f, escape())
	send(f, typed("kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk0gg")...)
	send(f, typed("v"+strings.Repeat("j", 16))...)
	shown := reversedText(f.View())
	assert.Equal(t, "row14row15r", shown, "the rows in view that the selection covers, the cursor's first character last")
}

// reversedText is the text a view draws reversed.
func reversedText(view string) string {
	var out strings.Builder
	for _, seg := range strings.Split(view, "\x1b[7m")[1:] {
		out.WriteString(ansi.Strip(strings.SplitN(seg, "\x1b[m", 2)[0]))
	}
	return out.String()
}

func TestAFieldLeftInVisualModeIsInNormalModeWhenTabbedBackTo(t *testing.T) {
	a := area("a")
	f := form.New(nil, a, text("b", field.Options{}))
	send(f, typed("abc")...)
	send(f, escape())
	send(f, typed("0v")...)
	assert.Contains(t, ansi.Strip(f.View()), "VISUAL")
	send(f, tab(), tab())
	assert.Contains(t, ansi.Strip(f.View()), "NORMAL")
	assert.NotContains(t, ansi.Strip(f.View()), "VISUAL")
	assert.Empty(t, reversedText(f.View()))
	assert.True(t, a.Normal())
}

func TestAWrappedSelectionLongerThanTheViewHighlightsEveryVisibleRowBeforeTheCursor(t *testing.T) {
	var lines []string
	for i := range 20 {
		lines = append(lines, fmt.Sprintf("%02d alpha bravo charlie delta echo foxtrot", i))
	}
	f := form.New(nil, field.NewArea(tuitest.PlainTheme(), field.Options{Name: "a", Initial: strings.Join(lines, "\n")}))
	f.Update(tea.WindowSizeMsg{Width: 24, Height: 12})
	send(f, escape())
	send(f, typed(strings.Repeat("k", 80)+"0v"+strings.Repeat("j", 25))...)
	rows := strings.Split(f.View(), "\n")[1:]
	cursor := -1
	for y, l := range rows {
		if strings.Contains(l, "\x1b_utena-cursor") {
			cursor = y
		}
	}
	require.Positive(t, cursor, "the cursor is below the first row of the view")
	require.NotContains(t, rows[0], "00 alpha", "the view has scrolled")
	for y, l := range rows[:cursor] {
		want := strings.TrimSpace(strings.TrimPrefix(ansi.Strip(l), "▎ "))
		assert.Equal(t, want, strings.TrimSpace(reversedText(l)), "row %d is wholly selected", y)
		assert.NotEmpty(t, want)
	}
	for _, l := range rows[cursor+1:] {
		assert.NotContains(t, l, "\x1b[7m", "no row after the cursor's is selected")
	}
}

func sized(f *form.Model, width int) *form.Model {
	f.Update(tea.WindowSizeMsg{Width: width, Height: 20})
	return f
}

func TestNarrowBCancelsWhileTheFieldIsEmpty(t *testing.T) {
	f := sized(form.New("t1", text("a", field.Options{})), 46)
	assert.Contains(t, keys(f), "b cancel")
	assert.Equal(t, form.Cancelled{Tag: "t1"}, send(f, tuitest.Key('b')))
}

func TestNarrowBAfterTextIsALetter(t *testing.T) {
	f := sized(form.New("t1", text("a", field.Options{})), 46)
	assert.Nil(t, send(f, typed("ab")...))
	assert.NotContains(t, keys(f), "b cancel")
	assert.Equal(t, form.Submitted{Tag: "t1", Values: map[string]string{"a": "ab"}}, send(f, enter()))
}

func TestWideBIsALetter(t *testing.T) {
	f := sized(form.New("t1", text("a", field.Options{})), 80)
	assert.NotContains(t, keys(f), "b cancel")
	assert.Nil(t, send(f, tuitest.Key('b')))
	assert.Equal(t, form.Submitted{Tag: "t1", Values: map[string]string{"a": "b"}}, send(f, enter()))
}

func keys(f *form.Model) string {
	var out []string
	for _, b := range f.Keys().ShortHelp() {
		out = append(out, b.Help().Key+" "+b.Help().Desc)
	}
	return strings.Join(out, " | ")
}

func TestNarrowBInAFormOfSeveralFieldsIsALetter(t *testing.T) {
	f := sized(form.New("t1", text("title", field.Options{}), text("description", field.Options{})), 46)
	assert.NotContains(t, keys(f), "b cancel")
	assert.Nil(t, send(f, append(typed("x"), tab(), tuitest.Key('b'))...))
	assert.Equal(t, form.Submitted{Tag: "t1", Values: map[string]string{"title": "x", "description": "b"}}, send(f, enter()))
}
