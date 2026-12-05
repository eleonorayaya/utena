package work_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShow_TheCreatorIsCreatedByElseTheMetadataCreatorAndAGateLinkIsTheTopLevelElseMetadata(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		item      string
		creator   string
		awaitType string
		awaitID   string
	}{
		"created_by only":            {`{"id":"t-1","created_by":"a"}`, "a", "", ""},
		"metadata creator only":      {`{"id":"t-1","metadata":{"creator":"b"}}`, "b", "", ""},
		"created_by wins":            {`{"id":"t-1","created_by":"a","metadata":{"creator":"b"}}`, "a", "", ""},
		"neither":                    {`{"id":"t-1","metadata":{"other":1}}`, "", "", ""},
		"a top-level gate link":      {`{"id":"t-1","await_type":"human","await_id":"L1"}`, "", "human", "L1"},
		"a metadata gate link":       {`{"id":"t-1","metadata":{"await_type":"human","await_id":"L2"}}`, "", "human", "L2"},
		"top level wins":             {`{"id":"t-1","await_id":"L1","metadata":{"await_id":"L2"}}`, "", "", "L1"},
		"metadata is a string":       {`{"id":"t-1","created_by":"a","metadata":"x"}`, "a", "", ""},
		"metadata is a list":         {`{"id":"t-1","metadata":[1]}`, "", "", ""},
		"metadata values not string": {`{"id":"t-1","metadata":{"creator":5,"await_id":{"a":1}}}`, "", "", ""},
		"metadata is null":           {`{"id":"t-1","metadata":null}`, "", "", ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, time.Minute)
			f.shim.ReplyFor("show", "["+tc.item+"]", "", 0)

			got, err := f.client.Show(context.Background(), "owner", "t-1")

			require.NoError(t, err)
			assert.Equal(t, tc.creator, got.Creator)
			assert.Equal(t, tc.awaitType, got.AwaitType)
			assert.Equal(t, tc.awaitID, got.AwaitID)
		})
	}
}
