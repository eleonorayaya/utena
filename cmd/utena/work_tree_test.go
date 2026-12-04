package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
)

func treeItem(id, title, typ, status, assignee, parent string, after ...string) api.WorkItem {
	return api.WorkItem{ID: id, Title: title, Type: typ, Status: status, Assignee: assignee, Parent: parent, Projects: []string{"utena"}, Tags: []string{}, After: after}
}

func TestPrintWorkTree_NestsTasksUnderPiecesInAfterOrderWithAStateEach(t *testing.T) {
	t.Parallel()
	list := api.WorkListResponse{
		Items: []api.WorkItem{
			treeItem("ut-x.2", "Stray task", "task", "open", "", "ut-x", "ut-x.1"),
			treeItem("ut-efl.4", "Docs", "task", "open", "", "ut-efl"),
			treeItem("ut-efl.3", "Merge", "task", "open", "", "ut-efl", "ut-efl.2", "ut-w"),
			treeItem("ut-efl.2", "Build", "task", "in_progress", "ws.impl", "ut-efl", "ut-efl.1"),
			treeItem("ut-efl.1", "Plan", "task", "closed", "ws.design", "ut-efl"),
			treeItem("ut-efl", "Readable work ls", "piece", "open", "", ""),
			treeItem("ut-empty", "Nothing yet", "piece", "open", "", ""),
		},
		WaitingOn: []api.WorkItem{treeItem("ut-x.1", "Plan elsewhere", "task", "open", "", "ut-x"), treeItem("ut-w", "Review", "task", "open", "", "ut-w0")},
	}
	var out bytes.Buffer

	printWorkTree(&out, list)

	assert.Equal(t, "STATE    TITLE             HOLDER     WAITS ON                         PROJECT  ID\npiece    Readable work ls  -          -                                utena    ut-efl\ndone       Plan            ws.design  -                                utena    ut-efl.1\nactive     Build           ws.impl    -                                utena    ut-efl.2\nwaiting    Merge           -          Build (ut-efl.2); Review (ut-w)  utena    ut-efl.3\nready      Docs            -          -                                utena    ut-efl.4\npiece    Nothing yet       -          -                                utena    ut-empty\nwaiting  Stray task        -          Plan elsewhere (ut-x.1)          utena    ut-x.2\n", out.String())
}

func TestPrintWorkTree_ATaskWaitsOnlyOnWhatIsNotClosed(t *testing.T) {
	t.Parallel()
	list := api.WorkListResponse{Items: []api.WorkItem{
		treeItem("ut-1", "Piece", "piece", "open", "", ""),
		treeItem("ut-1.1", "Done one", "task", "closed", "", "ut-1"),
		treeItem("ut-1.2", "Next", "task", "open", "", "ut-1", "ut-1.1", "ut-gone"),
	}, WaitingOn: []api.WorkItem{}}
	var out bytes.Buffer

	printWorkTree(&out, list)

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	assert.Equal(t, []string{"ready", "Next", "-", "-", "utena", "ut-1.2"}, strings.Fields(strings.Replace(lines[3], "  Next", "Next", 1)))
}

func TestPrintWorkTree_PrintsNothingForNoItems(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	printWorkTree(&out, api.WorkListResponse{})

	assert.Empty(t, out.String())
}

func TestIDLess_ComparesNumbersAsNumbers(t *testing.T) {
	t.Parallel()
	tests := []struct{ a, b string }{
		{"ut-efl.2", "ut-efl.10"},
		{"ut-2", "ut-10"},
		{"ut-1", "ut-1.1"},
		{"ut-1.9", "ut-2"},
		{"ut-a", "ut-b"},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s before %s", tc.a, tc.b), func(t *testing.T) {
			t.Parallel()
			assert.True(t, idLess(tc.a, tc.b))
			assert.False(t, idLess(tc.b, tc.a))
		})
	}
}
