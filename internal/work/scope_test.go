package work_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/work"
)

func TestInScope_IsThePieceOrAnIdBelowItNotABarePrefix(t *testing.T) {
	t.Parallel()
	pieces := []api.Piece{{ID: "ut-pj", Project: "a"}, {ID: "ut-2", Project: "a"}}

	for _, in := range []string{"ut-pj", "ut-pj.1", "ut-pj.1.1", "ut-2.7"} {
		assert.True(t, work.InScope(in, pieces), in)
	}
	for _, out := range []string{"ut-pjx", "ut-pjx.1", "ut-p", "ut-20.1", "ut-3", "", "ut-pj-1"} {
		assert.False(t, work.InScope(out, pieces), out)
	}
	assert.False(t, work.InScope("ut-pj", nil))
}

func TestNotReady_NeedsAnOpenTaskWhoseBlocksDependenciesAreAllClosed(t *testing.T) {
	t.Parallel()
	blocks := func(status string) work.Dependency { return work.Dependency{ID: "x", Type: "blocks", Status: status} }
	tests := map[string]struct {
		item work.Item
		want string
	}{
		"ready":                       {work.Item{Type: "task", Status: "open"}, ""},
		"closed blocker":              {work.Item{Type: "task", Status: "open", Dependencies: []work.Dependency{blocks("closed")}}, ""},
		"parent child is not a block": {work.Item{Type: "task", Status: "open", Dependencies: []work.Dependency{{ID: "p", Type: "parent-child", Status: "open"}}}, ""},
		"open blocker":                {work.Item{Type: "task", Status: "open", Dependencies: []work.Dependency{blocks("closed"), blocks("open")}}, "it waits for x (open)"},
		"blocker in progress":         {work.Item{Type: "task", Status: "open", Dependencies: []work.Dependency{blocks("in_progress")}}, "it waits for x (in_progress)"},
		"status not open":             {work.Item{Type: "task", Status: "in_progress"}, "its status is in_progress, not open"},
		"a piece":                     {work.Item{Type: "epic", Status: "open"}, "it is a piece, not a task"},
		"a bug":                       {work.Item{Type: "bug", Status: "open"}, "it is a bug, not a task"},
	}
	for name, tc := range tests {
		assert.Equal(t, tc.want, tc.item.NotReady(), name)
	}
}
