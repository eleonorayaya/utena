package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func goalRowText(view, title string) string {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, title) {
			return strings.Join(strings.Fields(l), " ")
		}
	}
	return ""
}

func TestTUIGoals_EachRowNamesItsStateInWords(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		for _, noColor := range []bool{false, true} {
			m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{noColor: noColor}, size[0], size[1])
			press(m, "g")
			view := plain(m)
			for title, state := range map[string]string{
				"Shared server storage": "waiting on you",
				"Dashboard":             "working",
				"Mobile client":         "ready",
			} {
				assert.Contains(t, goalRowText(view, title), state, "%v noColor=%v %s", size, noColor, title)
			}
			assert.Contains(t, goalRowText(view, "Retry queue"), "blocked")
		}
	}
}
