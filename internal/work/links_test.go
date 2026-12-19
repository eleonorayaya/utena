package work_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const linkedTask = `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task","labels":["project:alpha"],"metadata":{"creator":"owner","links":["https://a.example/1","https://a.example/2"]}}]`

func TestClient_ShowReadsTheLinksFromTheMetadata(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", linkedTask, "", 0)

	it, err := f.client.Show(context.Background(), "owner", "t-1.1")

	require.NoError(t, err)
	assert.Equal(t, []string{"https://a.example/1", "https://a.example/2"}, it.Links)
	assert.Equal(t, it.Links, it.API().Links)
}

func TestClient_AnItemWithoutLinksHasNoneAndTheJSONOmitsThem(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", taskJSON, "", 0)

	it, err := f.client.Show(context.Background(), "owner", "t-1.1")

	require.NoError(t, err)
	assert.Empty(t, it.Links)
	assert.Nil(t, it.API().Links)
}

func TestClient_LinksInMetadataThatAreNotStringsAreIgnored(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task","metadata":{"links":["https://a.example/1",7,null,""]}}]`, "", 0)

	it, err := f.client.Show(context.Background(), "owner", "t-1.1")

	require.NoError(t, err)
	assert.Equal(t, []string{"https://a.example/1"}, it.Links)
}

func TestClient_EditLinksReadsTheItemThenWritesTheWholeArrayInOneUpdate(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", linkedTask, "", 0)

	err := f.client.EditLinks(context.Background(), "owner", "t-1.1", []string{"https://a.example/3", "https://a.example/1"}, []string{"https://a.example/2", "https://a.example/none"})

	require.NoError(t, err)
	assert.Equal(t, [][]string{
		{"show", "t-1.1", "--json", "--readonly"},
		{"update", "t-1.1", "--metadata", `{"links":["https://a.example/1","https://a.example/3"]}`},
	}, f.args())
}

func TestClient_EditLinksRemovingTheLastOneWritesAnEmptyArray(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task","metadata":{"links":["https://a.example/1"]}}]`, "", 0)

	require.NoError(t, f.client.EditLinks(context.Background(), "owner", "t-1.1", nil, []string{"https://a.example/1"}))

	assert.Equal(t, []string{"update", "t-1.1", "--metadata", `{"links":[]}`}, f.args()[1])
}

func TestClient_EditLinksRefusesBadInputBeforeAnyCall(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		id          string
		add, remove []string
	}{
		"a bad id":      {"bad id", []string{"https://a.example"}, nil},
		"nothing to do": {"t-1.1", nil, nil},
		"a bad link":    {"t-1.1", []string{"ftp://a.example"}, nil},
		"a bad removal": {"t-1.1", nil, []string{"nope"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)

			err := f.client.EditLinks(context.Background(), "owner", tc.id, tc.add, tc.remove)

			require.Error(t, err)
			assert.Empty(t, f.shim.Calls())
		})
	}
}

func TestClient_EditLinksHoldsAtMostTwentyAndADuplicateAddsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	have := `[{"id":"t-1.1","title":"A","status":"open","issue_type":"task","metadata":{"links":[`
	for i := 0; i < 20; i++ {
		if i > 0 {
			have += ","
		}
		have += `"https://a.example/` + string(rune('a'+i)) + `"`
	}
	have += `]}}]`
	f.shim.ReplyFor("show", have, "", 0)

	require.Error(t, f.client.EditLinks(context.Background(), "owner", "t-1.1", []string{"https://a.example/new"}, nil))
	require.NoError(t, f.client.EditLinks(context.Background(), "owner", "t-1.1", []string{"https://a.example/a"}, nil), "a duplicate adds nothing")
	got := f.args()
	require.Len(t, got, 3, "the refused edit wrote nothing")
	assert.Equal(t, "update", got[2][0])
}

func TestClient_NewTaskAndGoalPutTheLinksInTheCreateMetadata(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("show", linkedTask, "", 0)
	f.shim.ReplyFor("create", "t-1.2\n", "", 0)
	links := []string{"https://a.example/1", "https://a.example/1", "https://a.example/2"}

	_, err := f.client.NewTask(context.Background(), "owner", "T", "t-1.1", "", "owner", nil, nil, links)
	require.NoError(t, err)
	_, err = f.client.NewGoal(context.Background(), "owner", "G", "alpha", "owner", nil, links[:1])
	require.NoError(t, err)

	got := f.args()
	assert.Equal(t, []string{"create", "--title=T", "-t", "task", "--parent", "t-1.1", "-l", "project:alpha,utena:approver:owner", "--silent", "--metadata", `{"links":["https://a.example/1","https://a.example/2"]}`}, got[1])
	assert.Equal(t, []string{"create", "--title=G", "-t", "epic", "-l", "project:alpha,utena:approver:owner", "--silent", "--metadata", `{"links":["https://a.example/1"]}`, "--id=g-1"}, got[2])
}

func TestClient_NewWithABadLinkMakesNoCreateCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)

	_, err := f.client.NewGoal(context.Background(), "owner", "G", "alpha", "owner", nil, []string{"javascript:alert(1)"})

	require.Error(t, err)
	assert.Empty(t, f.shim.Calls())
}

func TestClient_NewWithNoLinksSendsNoMetadata(t *testing.T) {
	t.Parallel()
	f := newFixture(t, time.Minute)
	f.shim.ReplyFor("create", "t-9\n", "", 0)

	_, err := f.client.NewGoal(context.Background(), "owner", "G", "alpha", "owner", nil, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"create", "--title=G", "-t", "epic", "-l", "project:alpha,utena:approver:owner", "--silent", "--id=g-1"}, f.args()[0])
}
