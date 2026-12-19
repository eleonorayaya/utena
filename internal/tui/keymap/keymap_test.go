package keymap

import (
	"sync"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestBindMatchesAnyOfItsKeysAndListsOneHelpKey(t *testing.T) {
	b := Bind("?", "close", "?", "esc")
	assert.True(t, key.Matches(tea.KeyPressMsg{Code: '?', Text: "?"}, b))
	assert.True(t, key.Matches(tea.KeyPressMsg{Code: tea.KeyEscape}, b))
	assert.False(t, key.Matches(tea.KeyPressMsg{Code: 'x', Text: "x"}, b))
	assert.Equal(t, key.Help{Key: "?", Desc: "close"}, b.Help())
}

func TestPageKeysAndNoKeys(t *testing.T) {
	a := Bind("n", "next", "n")
	k := PageKeys{Short: []key.Binding{a}, Full: [][]key.Binding{{a}}}
	assert.Len(t, k.ShortHelp(), 1)
	assert.Len(t, k.FullHelp(), 1)
	assert.Empty(t, NoKeys.ShortHelp())
	assert.Empty(t, NoKeys.FullHelp())
}

func TestIsNavIsTrueOnlyForABindingOfNavigationKeysOnly(t *testing.T) {
	assert.True(t, IsNav(Bind("j", "down", "j", "down")))
	assert.True(t, IsNav(Bind("pgup", "scroll up", "pgup", "ctrl+u")))
	assert.False(t, IsNav(Bind("j", "pick", "j", "enter")), "one key that is not navigation")
	assert.False(t, IsNav(Bind("enter", "open", "enter")))
	assert.False(t, IsNav(Bind("]c", "next hunk")), "a binding with no keys")
	assert.False(t, IsNav(Act("h", "old side", "h", "left")), "made with Act")
}

func TestABindingWithTheHelpOfAnActBindingIsStillNavigationWhenMadeWithBind(t *testing.T) {
	Act("h", "old side", "h", "left")
	assert.True(t, IsNav(Bind("h", "old side", "h", "left")))
}

func TestActAndIsNavCanRunAtOnce(t *testing.T) {
	nav := Bind("j", "down", "j", "down")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 200 {
				Act("h", "old side", "h", "left")
			}
		}()
		go func() {
			defer wg.Done()
			for range 200 {
				IsNav(nav)
			}
		}()
	}
	wg.Wait()
}

func TestADisabledBindingIsNotEnabled(t *testing.T) {
	a := Bind("n", "next", "n")
	a.SetEnabled(false)
	assert.False(t, a.Enabled())
}
