package thread_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/thread"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func text(rows []string) string { return ansi.Strip(strings.Join(rows, "\n")) }

var sent = api.Comment{Number: 3, Author: "rev", Body: "why?", Sent: true, Replies: []api.CommentReply{{Author: "impl", Body: "so"}}}

func TestTheReadersLookHasNoBarAndTagsItsStates(t *testing.T) {
	th := tuitest.PlainTheme()
	assert.Equal(t, "#3 rev\nwhy?\n↳ impl: so", text(thread.Lines(th, sent, 30, thread.Look{}, false, false)))
	d := api.Comment{Number: 4, Author: "me", Body: "x", Outdated: true}
	assert.Equal(t, "#4 me [draft, outdated]\nx", text(thread.Lines(th, d, 30, thread.Look{}, false, true)))
	r := sent
	r.Resolved = &api.CommentResolved{In: 2}
	assert.Equal(t, "#3 rev [resolved in v2] why?", text(thread.Lines(th, r, 40, thread.Look{}, true, false)))
}

func TestTheBarLookMarksSentAndDraftAndQuotesAnOutdatedThread(t *testing.T) {
	th := tuitest.PlainTheme()
	look := thread.Look{Bar: true}
	assert.Equal(t, "│ #3 rev\n│ why?\n│ ↳ impl: so", text(thread.Lines(th, sent, 30, look, false, false)))
	d := api.Comment{Number: 4, Body: "x", Quote: "old"}
	assert.Equal(t, "┆ draft · not sent · outdated\n┆ old\n┆ x", text(thread.Lines(th, d, 30, look, false, true)))
	r := sent
	r.Resolved = &api.CommentResolved{In: 2}
	assert.Equal(t, "│ ✓ #3 rev resolved in v2 · why?", text(thread.Lines(th, r, 40, look, true, false)))
}

func TestTheBarLookDrawsTheAuthorSecondaryAndBoldAndTheRuleFaint(t *testing.T) {
	th := tuitest.RoleTheme()
	frame := strings.Join(thread.Lines(th, sent, 30, thread.Look{Bar: true}, false, false), "\n")
	tuitest.RequireBold(t, th, frame, theme.RoleTextSecondary, "#3 rev")
	tuitest.RequireFg(t, th, frame, theme.RoleTextFaint, "│")
	assert.NotContains(t, frame, th.Fg(theme.RoleBrand).Render("#3 rev"))
}

func TestTheBarLookNamesTheLinesAndNestsTheRepliesOnlyWhenAsked(t *testing.T) {
	th := tuitest.PlainTheme()
	look := thread.Look{Bar: true, Lines: "lines 2-3", Nest: true}
	assert.Equal(t, "│ #3 rev  lines 2-3\n│ why?\n│   ↳ impl: so", text(thread.Lines(th, sent, 30, look, false, false)))
	d := api.Comment{Number: 4, Body: "x"}
	assert.Equal(t, "┆ draft · not sent  line 2\n┆ x", text(thread.Lines(th, d, 30, thread.Look{Bar: true, Lines: "line 2"}, false, false)))
	o := api.Comment{Number: 5, Author: "me", Body: "x", Quote: "old", Sent: true}
	assert.Equal(t, "│ #5 me · outdated\n│ old\n│ x", text(thread.Lines(th, o, 30, thread.Look{Bar: true, Nest: true}, false, true)))
	assert.Equal(t, "│ #3 rev\n│ why?\n│ ↳ impl: so", text(thread.Lines(th, sent, 30, thread.Look{Bar: true}, false, false)), "the diff look is unchanged")
}

func TestTheNestedRepliesFitTheWidth(t *testing.T) {
	for _, row := range thread.Lines(tuitest.PlainTheme(), sent, 8, thread.Look{Bar: true, Nest: true}, false, false) {
		assert.LessOrEqual(t, ansi.StringWidth(row), 8)
	}
}

func TestTheRowsFitTheWidthIncludingTheBar(t *testing.T) {
	for _, row := range thread.Lines(tuitest.PlainTheme(), sent, 8, thread.Look{Bar: true}, false, false) {
		assert.LessOrEqual(t, ansi.StringWidth(row), 8)
	}
}
