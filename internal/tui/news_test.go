package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var release = Release{ID: "r2", Items: []string{"Review tasks where they sit in their goal", "Comment on lines in attachments and send them as one review"}}

func newsModel(seen string, marks *[]string, w int) *Model {
	m := New(Options{Root: &testPage{}, NoColor: true, Notes: &release, News: NewsStore{Seen: seen, MarkSeen: func(id string) { *marks = append(*marks, id) }}})
	return sized(m, w, 24)
}

func TestHeaderHintsAtUnseenNewsOnTheFirstPage(t *testing.T) {
	var marks []string
	m := newsModel("r1", &marks, 100)
	_, _ = m.Update(NeedMsg{N: 5})
	assert.Contains(t, lines(m)[0], "◆ 5 need you   ✦ what’s new")
	assert.Contains(t, lines(m)[len(lines(m))-1], "W what’s new")
	_, _ = m.Update(PushMsg{Page: &testPage{}})
	assert.NotContains(t, lines(m)[0], "what’s new", "only on the first page")
}

func TestNoHintWhenReadOrEmpty(t *testing.T) {
	var marks []string
	assert.NotContains(t, lines(newsModel("r2", &marks, 100))[0], "what’s new")
	m := sized(New(Options{Root: &testPage{}, Notes: &Release{ID: "x"}}), 100, 20)
	assert.NotContains(t, lines(m)[0], "what’s new")
	key(m, "W")
	assert.False(t, m.news, "nothing to read")
}

func TestOpeningListsTheChangesAndReadingClearsTheHint(t *testing.T) {
	var marks []string
	m := newsModel("", &marks, 100)
	cmd := key(m, "W")
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	assert.Equal(t, []string{"r2"}, marks)
	body := strings.Join(lines(m), "\n")
	assert.Contains(t, body, "What’s new")
	assert.Contains(t, body, "✦ Review tasks where they sit in their goal")
	assert.Contains(t, body, "✦ Comment on lines in attachments")
	assert.Contains(t, lines(m)[len(lines(m))-1], "esc close")
	key(m, "esc")
	assert.False(t, m.news)
	assert.NotContains(t, lines(m)[0], "what’s new", "cleared once read")
	assert.Nil(t, key(m, "W"), "opening it again stores nothing")
	assert.Equal(t, []string{"r2"}, marks)
	key(m, "W")
	assert.False(t, m.news, "W closes it")
}

func TestKeysUnderNewsDoNotReachThePage(t *testing.T) {
	p := &testPage{}
	m := sized(New(Options{Root: p, Notes: &release}), 100, 20)
	key(m, "W")
	key(m, "n")
	assert.Empty(t, p.got)
	cmd := key(m, "q")
	require.NotNil(t, cmd)
}

func TestNewsFitsEveryWidthWithTheHint(t *testing.T) {
	for w := 46; w <= 210; w += 5 {
		var marks []string
		m := newsModel("", &marks, w)
		_, _ = m.Update(NeedMsg{N: 12})
		for _, open := range []bool{false, true} {
			m.news = open
			for _, l := range lines(m) {
				require.LessOrEqual(t, len([]rune(l)), w, "w=%d %q", w, l)
			}
		}
	}
}

func TestBuiltInNotesHaveAnIDAndItems(t *testing.T) {
	assert.NotEmpty(t, Notes.ID)
	assert.NotEmpty(t, Notes.Items)
}
