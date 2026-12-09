package bd_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPI_APauseIsOneBatchWithAPauseKindAndNoLink(t *testing.T) {
	t.Parallel()
	route := func(s seen) reply {
		if s.Method == http.MethodPost {
			return ok(`{"items":[{"kind":"create","issue_id":"ut-g2"},{"kind":"dep_add"}],"keys":{"g":"ut-g2"}}`)
		}
		return ok(`{"id":"ut-g2","issue_type":"gate","metadata":{"await_type":"pause"}}`)
	}
	f := newFake(t, route)

	_, err := f.run("w.a", "gate", "create", "--type", "pause", "--blocks", "ut-5", "--title=waiting for the vendor", "--json")

	require.NoError(t, err)
	reqs := f.Requests()
	require.Len(t, reqs, 2)
	assert.JSONEq(t, `{"actor":"w.a","items":[
		{"kind":"create","create":{"key":"g","title":"waiting for the vendor","issue_type":"gate","priority":2,"metadata":{"await_type":"pause","creator":"w.a"}}},
		{"kind":"dep_add","dep_add":{"source":{"id":"ut-5"},"target":{"key":"g"},"type":"blocks"}}]}`, reqs[0].Body)
}
