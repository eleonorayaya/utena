package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func storedLinkFake(links []string, notes string) *tuiFake {
	f := docFake(tuiDocSample)
	f.showFn = func(id string) (api.WorkShowResponse, error) {
		return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: notes, Links: links}}, nil
	}
	return f
}

func TestTUILinks_StoredLinksComeFirstThenTheWaitsThenTheNotesWithoutRepeats(t *testing.T) {
	t.Parallel()

	f := storedLinkFake([]string{"https://example.com/pr/9", "https://example.com/doc"}, "see https://example.com/doc and https://example.com/other")
	setTaskLink(f, tuiDocLink)
	m := openSignOff(t, f, 120, 35)
	settle(m, m.showCmd(m.item.wait))

	assert.Equal(t, []string{"https://example.com/pr/9", "https://example.com/doc", tuiDocLink, "https://example.com/other"}, m.itemLinks(&m.item))
}

func TestTUILinks_EveryStoredLinkIsListedAsGiven(t *testing.T) {
	t.Parallel()

	m := openBlockedTask(t, storedLinkFake([]string{"ftp://example.com/x", "--help", "https://example.com/ok"}, ""), 100, 30)
	settle(m, m.showCmd(m.item.wait))

	assert.Equal(t, []string{"ftp://example.com/x", "--help", "https://example.com/ok"}, m.itemLinks(&m.item))
}

func TestTUILinks_AStoredLinkOpensThroughTheBrowserPathAndShowsInTheLinksBlock(t *testing.T) {
	t.Parallel()

	f := storedLinkFake([]string{"https://example.com/pr/9"}, "")
	m := openBlockedTask(t, f, 100, 30)
	settle(m, m.showCmd(m.item.wait))

	viewHas(t, plain(m), "▤ https://example.com/pr/9", "⏎ open it in the browser")
	settle(m, press(m, "enter"))
	assert.Equal(t, []string{"https://example.com/pr/9"}, f.opens)
}

func TestTUILinks_TheGoalPageKeepsTheGoalsStoredLinks(t *testing.T) {
	t.Parallel()

	m := newTestModel(storedLinkFake(nil, ""), tuiOptions{}, 120, 35)
	g := m.data.goals[0]
	g.item.Links = []string{"https://example.com/goal"}
	m.enterGoal(g, false)

	assert.Equal(t, []string{"https://example.com/goal"}, m.goalItem.links)
}
