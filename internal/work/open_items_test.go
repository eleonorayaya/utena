package work_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

func TestClient_OpenItemsAsksForTheValidIdsInOneShowAndDropsClosedOnes(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1","title":"One","status":"open","issue_type":"task"},{"id":"t-2","title":"Two","status":"closed","issue_type":"task"}]`, "", 0)

	items, err := f.client.OpenItems(context.Background(), "owner", []string{"t-1", "t-2", "--bad"})

	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "t-1", items[0].ID)
	require.Len(t, f.shim.Calls(), 1)
	assert.Equal(t, append(f.prefix(), "show", "t-1", "t-2", "--json", "--readonly"), f.shim.Calls()[0].Args)
}

func TestClient_OpenItemsOfNoValidIdsMakesNoCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	items, err := f.client.OpenItems(context.Background(), "owner", []string{"--bad"})

	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Empty(t, f.shim.Calls())
}

func TestClient_OpenItemsOfIdsBdDoesNotKnowIsNone(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", "", "Issue t-9 not found", 1)

	items, err := f.client.OpenItems(context.Background(), "owner", []string{"t-9"})

	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestClient_ListAllAddsAllToTheDefaultList(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("list", "[]", "", 0)

	_, err := f.client.List(context.Background(), "owner", work.ListOptions{All: true})

	require.NoError(t, err)
	require.Len(t, f.shim.Calls(), 1)
	assert.Equal(t, append(f.prefix(), "list", "--json", "--limit", "100", "--all", "--readonly"), f.shim.Calls()[0].Args)
}
