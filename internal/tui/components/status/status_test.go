package status_test

import (
	"slices"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var kinds = []status.Kind{status.Open, status.Needs, status.Progress, status.Done, status.Blocked, status.SentBack, status.External, status.Paused}

func host(th *theme.Theme) *tuitest.Host {
	return &tuitest.Host{
		Theme: th,
		Draw: func(t *theme.Theme) string {
			out := ""
			for _, k := range kinds {
				out += k.View(t) + "  " + k.Glyph(t) + "\n"
			}
			return out
		},
	}
}

func TestEveryStateGolden(t *testing.T) {
	tuitest.Golden(t, "light", host(tuitest.Theme()))
}

func TestNoColorKeepsTheGlyphAndTheWord(t *testing.T) {
	th := tuitest.PlainTheme()
	assert.Equal(t, "◆ needs you", status.Needs.View(th))
	assert.Equal(t, "‖ paused", status.Paused.View(th))
	for _, k := range kinds {
		assert.Equal(t, ansi.Strip(k.View(th)), k.View(th))
	}
}

func store(me string, items ...api.WorkItem) work.Store {
	w, _ := work.New(nil).Update(work.Identified{Principal: me})
	w, _ = w.Update(work.Listed{List: api.WorkListResponse{Items: items}})
	return w
}

func TestAnItemShowsTheStateTheStoreGives(t *testing.T) {
	items := []api.WorkItem{
		{ID: "a", Type: "task", Status: "closed", Done: true},
		{ID: "mine", Type: "task", Status: "in_progress", Done: true, Approver: "owner"},
		{ID: "theirs", Type: "task", Status: "in_progress", Done: true, Approver: "other"},
		{ID: "b", Type: "task", Status: "blocked"},
		{ID: "run", Type: "task", Status: "in_progress"},
		{ID: "free", Type: "task", Status: "open"},
		{ID: "waits", Type: "task", Status: "open", After: []string{"run"}},
		{ID: "ready", Type: "task", Status: "open", After: []string{"a"}},
	}
	w := store("owner", items...)
	for _, tc := range []struct {
		id   string
		want status.Kind
	}{
		{"a", status.Done},
		{"mine", status.Needs},
		{"theirs", status.Progress},
		{"b", status.Blocked},
		{"run", status.Progress},
		{"free", status.Open},
		{"waits", status.Blocked},
		{"ready", status.Open},
	} {
		i := slices.IndexFunc(items, func(x api.WorkItem) bool { return x.ID == tc.id })
		assert.Equal(t, tc.want, status.Of(w, items[i]), tc.id)
	}
}
