package work_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

const aliasPerson = "person:ann"

const (
	storedItem = `[{"id":"ut-1","status":"in_progress","assignee":"owner","created_by":"owner","labels":["project:alpha"]}]`
	ownItem    = `[{"id":"ut-2","status":"in_progress","assignee":"person:ann","created_by":"w1.a1","labels":["project:alpha"]}]`
)

func TestOwnerAlias_ReadsTheStoredOwnerAsTheNamedPerson(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.client.WithOwnerAlias(aliasPerson)
	f.shim.Reply(storedItem, "", 0)

	it, err := f.client.Show(context.Background(), "owner", "ut-1")

	require.NoError(t, err)
	assert.Equal(t, aliasPerson, it.Assignee)
	assert.Equal(t, aliasPerson, it.Creator)
	assert.Equal(t, aliasPerson, f.client.OwnerAlias())
}

func TestOwnerAlias_WithNoAliasTheStoredOwnerStaysOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.Reply(storedItem, "", 0)

	it, err := f.client.Show(context.Background(), "owner", "ut-1")

	require.NoError(t, err)
	assert.Equal(t, "owner", it.Assignee)
	assert.Equal(t, "owner", it.Creator)
	assert.Empty(t, f.client.OwnerAlias())
}

func TestOwnerAlias_AnActorThatIsNotOwnerIsLeftAlone(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.client.WithOwnerAlias(aliasPerson)
	f.shim.Reply(ownItem, "", 0)

	it, err := f.client.Show(context.Background(), "owner", "ut-2")

	require.NoError(t, err)
	assert.Equal(t, aliasPerson, it.Assignee)
	assert.Equal(t, "w1.a1", it.Creator)
}

func TestOwnerAlias_MineForThePersonAlsoListsWhatOwnerHoldsAndMergesById(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.client.WithOwnerAlias(aliasPerson)
	mine := []string{"list", "--json", "--limit", fmt.Sprint(work.ListLimit), "--assignee"}
	f.shim.ReplyWhen(append(slices.Clone(mine), aliasPerson), ownItem[:len(ownItem)-1]+","+storedItem[1:], "", 0)
	f.shim.ReplyWhen(append(slices.Clone(mine), "owner"), storedItem, "", 0)

	items, err := f.client.List(context.Background(), aliasPerson, work.ListOptions{Kind: work.ListMine})

	require.NoError(t, err)
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID+":"+it.Assignee)
	}
	assert.Equal(t, []string{"ut-2:person:ann", "ut-1:person:ann"}, ids)
	assert.Len(t, f.shim.Calls(), 2)
}

func TestOwnerAlias_MineForSomeoneElseAsksOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.client.WithOwnerAlias(aliasPerson)
	f.shim.Reply(ownItem, "", 0)

	_, err := f.client.List(context.Background(), "w1.a1", work.ListOptions{Kind: work.ListMine})

	require.NoError(t, err)
	assert.Len(t, f.shim.Calls(), 1)
}

func TestOwnerAlias_HeldByThePersonAlsoAsksForOwnerAndMerges(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.client.WithOwnerAlias(aliasPerson)
	f.shim.ReplyWhen([]string{"list", "--status", "in_progress", "--assignee", aliasPerson}, ownItem, "", 0)
	f.shim.ReplyWhen([]string{"list", "--status", "in_progress", "--assignee", "owner"}, storedItem, "", 0)

	held, err := f.client.HeldBy(context.Background(), aliasPerson)

	require.NoError(t, err)
	var ids []string
	for _, it := range held {
		ids = append(ids, it.ID)
	}
	assert.Equal(t, []string{"ut-2", "ut-1"}, ids)
}
