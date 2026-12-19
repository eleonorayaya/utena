package readerpage_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestARangeOfLinesIsDrawnInTheSelectionRole(t *testing.T) {
	th := theme.New(config.Theme{}, true, false)
	r, _, _ := build(t, th, 60, 8, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	on := strings.SplitN(th.Selected().Render("x"), "x", 2)[0]
	rows := strings.Split(r.page.View(), "\n")
	find := func(s string) string {
		for _, l := range rows {
			if strings.Contains(l, s) {
				return l
			}
		}
		t.Fatalf("no row with %q", s)
		return ""
	}
	for _, s := range []string{"beta", "gamma"} {
		assert.Contains(t, find(s), on+s, s)
	}
	for _, s := range []string{"alpha", "delta"} {
		assert.NotContains(t, find(s), on+s, s)
	}
}

func TestASingleLineCursorIsNotTinted(t *testing.T) {
	th := theme.New(config.Theme{}, true, false)
	r, _, _ := build(t, th, 60, 8, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	assert.NotContains(t, r.page.View(), th.Selected().Render("alpha"))
}
