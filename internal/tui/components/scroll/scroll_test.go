package scroll_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/scroll"
)

func lines(n int) string {
	l := make([]string, n)
	for i := range l {
		l[i] = fmt.Sprintf("line %d", i)
	}
	return strings.Join(l, "\n")
}

func sized(h int) scroll.Model {
	m := scroll.New()
	m.Update(tea.WindowSizeMsg{Width: 20, Height: h})
	return m
}

func shown(m scroll.Model) []string {
	l := strings.Split(m.View(), "\n")
	for i := range l {
		l[i] = strings.TrimRight(l[i], " ")
	}
	return l
}

func TestModel_ASelectionNearTheTopStaysAtTheTop(t *testing.T) {
	t.Parallel()
	m := sized(5)
	m.Layout(lines(30), scroll.Selection{ID: "a", From: 1, To: 1})
	assert.Equal(t, "line 0", shown(m)[0])
}

func TestModel_ASelectionBelowTheViewScrollsToKeepContextBelowIt(t *testing.T) {
	t.Parallel()
	m := sized(6)
	m.Layout(lines(30), scroll.Selection{ID: "a", From: 10, To: 11})
	got := shown(m)
	assert.Equal(t, "line 8", got[0])
	assert.Equal(t, "line 13", got[len(got)-1])
}

func TestModel_ASelectionTallerThanTheViewShowsItsFirstLine(t *testing.T) {
	t.Parallel()
	m := sized(3)
	m.Layout(lines(30), scroll.Selection{ID: "a", From: 10, To: 20})
	assert.Equal(t, "line 10", shown(m)[0])
}

func TestModel_ASelectionAboveTheViewScrollsBackUpToIt(t *testing.T) {
	t.Parallel()
	m := sized(5)
	m.Layout(lines(30), scroll.Selection{ID: "a", From: 20, To: 20})
	m.Layout(lines(30), scroll.Selection{ID: "b", From: 4, To: 4})
	assert.Equal(t, "line 4", shown(m)[0])
}

func TestModel_TheLastSelectionScrollsToTheEndOfTheContent(t *testing.T) {
	t.Parallel()
	m := sized(5)
	m.Layout(lines(30), scroll.Selection{ID: "a", From: 26, To: 27, Last: true})
	got := shown(m)
	assert.Equal(t, "line 29", got[len(got)-1])
	assert.Equal(t, "line 25", got[0])
}

func TestModel_TheEndIsNotShownWhenItWouldHideTheLastSelection(t *testing.T) {
	t.Parallel()
	m := sized(5)
	m.Layout(lines(30), scroll.Selection{ID: "a", From: 10, To: 10, Last: true})
	assert.Equal(t, "line 10", shown(m)[0])
}

func TestModel_ALastSelectionTallerThanTheViewStillShowsItsFirstLine(t *testing.T) {
	t.Parallel()
	m := sized(3)
	m.Layout(lines(30), scroll.Selection{ID: "a", From: 25, To: 29, Last: true})
	assert.Equal(t, "line 25", shown(m)[0])
}

func TestModel_PagingMovesAndTheSameSelectionDoesNotSnapBack(t *testing.T) {
	t.Parallel()
	m := sized(5)
	sel := scroll.Selection{ID: "a", From: 0, To: 0}
	m.Layout(lines(30), sel)
	assert.True(t, m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}))
	m.Layout(lines(30), sel)
	assert.Equal(t, "line 5", shown(m)[0])
	assert.True(t, m.Update(tea.KeyPressMsg{Code: tea.KeyPgUp}))
	assert.Equal(t, "line 0", shown(m)[0])
}

func TestModel_FollowScrollsToTheSelectionAgainAfterPaging(t *testing.T) {
	t.Parallel()
	m := sized(5)
	sel := scroll.Selection{ID: "a", From: 0, To: 0}
	m.Layout(lines(30), sel)
	m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	m.Follow()
	m.Layout(lines(30), sel)
	assert.Equal(t, "line 0", shown(m)[0])
}

func TestModel_OtherKeysAreNotHandled(t *testing.T) {
	t.Parallel()
	m := sized(5)
	assert.False(t, m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"}))
}

func TestModel_ItListsPageUpAndPageDownInItsHelp(t *testing.T) {
	t.Parallel()
	k := scroll.New().Keys()
	assert.Equal(t, "pgup", k[0].Help().Key)
	assert.Equal(t, "pgdn", k[1].Help().Key)
}
