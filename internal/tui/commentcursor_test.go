package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func intp(n int) *int { return &n }

// openComments opens the reader on a four line document with a sent thread on line 1 and a draft on line 3, beside
// the task when w is wide (the panel) and as a page when it is narrow.
func openComments(t *testing.T, w int) *Model {
	t.Helper()
	at := func(n, line int, sent bool, body string) api.Comment {
		return api.Comment{
			Number: n, Artifact: "a.txt", Version: 1, LineFrom: line, LineTo: line, Author: "ann", Body: body,
			Sent: sent, CurVersion: 1, CurFrom: intp(line), CurTo: intp(line), CreatedAt: time.Now(),
		}
	}
	m := New(Options{
		Artifacts: tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t2": {{Name: "a.txt", Body: "alpha\nbeta\ngamma\ndelta"}}}),
		Comments:  tuitest.NewFakeComments(at(1, 1, true, "a thread"), at(2, 3, false, "a draft")),
		NoColor:   true,
		Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{
			"task": func(id string, s *store.Stores, t *theme.Theme) common.Page {
				return taskpage.New(id, s.Work, s.Artifacts, s.Comments, s.Diff, t)
			},
		},
	})
	sized(m, w, 30)
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "t2", Type: "task", Status: "open", Title: "Test it"}}}})
	_, cmd := m.Update(common.OpenMsg{Route: "task", ID: "t2"})
	runAll(m, cmd)
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	runAll(m, cmd)
	deliverAll(m, send(m, "v"))
	return m
}

func typeAll(m *Model, s string) {
	for _, r := range s {
		deliverAll(m, send(m, string(r)))
	}
}

// cursorAt is the row of the frame the real cursor is on, with the cells before it and from it on, once it is a
// bar and the frame holds no marker.
func cursorAt(t *testing.T, m *Model) (before, after string, y int) {
	t.Helper()
	v := m.View()
	require.NotNil(t, v.Cursor)
	assert.Equal(t, tea.CursorBar, v.Cursor.Shape)
	assert.NotContains(t, v.Content, "\x1b_")
	rows := strings.Split(ansi.Strip(v.Content), "\n")
	require.Less(t, v.Cursor.Y, len(rows))
	row := rows[v.Cursor.Y]
	return ansi.Cut(row, 0, v.Cursor.X), ansi.Cut(row, v.Cursor.X, ansi.StringWidth(row)), v.Cursor.Y
}

func TestTheCommentBoxCursorIsABarWhereTheTextEndsBesideTheTaskAndAsAPage(t *testing.T) {
	for name, w := range map[string]int{"panel": 160, "page": 100} {
		t.Run(name, func(t *testing.T) {
			t.Run("end of the line", func(t *testing.T) {
				m := openComments(t, w)
				deliverAll(m, send(m, "c"))
				typeAll(m, "abcd")
				before, _, _ := cursorAt(t, m)
				assert.True(t, strings.HasSuffix(before, "│abcd"), before)
			})
			t.Run("mid line", func(t *testing.T) {
				m := openComments(t, w)
				deliverAll(m, send(m, "c"))
				typeAll(m, "abcd")
				deliverAll(m, send(m, "left"))
				deliverAll(m, send(m, "left"))
				before, after, _ := cursorAt(t, m)
				assert.True(t, strings.HasSuffix(before, "│ab"), before)
				assert.True(t, strings.HasPrefix(after, "cd"), after)
			})
			t.Run("second line", func(t *testing.T) {
				m := openComments(t, w)
				deliverAll(m, send(m, "c"))
				typeAll(m, "ab")
				_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
				runAll(m, cmd)
				typeAll(m, "cd")
				before, _, y := cursorAt(t, m)
				assert.True(t, strings.HasSuffix(before, "│cd"), before)
				top := -1
				for i, r := range strings.Split(ansi.Strip(m.View().Content), "\n") {
					if strings.Contains(r, "╭") {
						top = i
					}
				}
				assert.Equal(t, top+2, y, "the second row of the box")
			})
			t.Run("wrapped line", func(t *testing.T) {
				m := openComments(t, w)
				deliverAll(m, send(m, "c"))
				typeAll(m, strings.Repeat("word ", 40)+"tail")
				before, _, y := cursorAt(t, m)
				assert.True(t, strings.HasSuffix(before, "tail"), before)
				assert.Greater(t, y, 0)
				top := -1
				for i, r := range strings.Split(ansi.Strip(m.View().Content), "\n") {
					if strings.Contains(r, "╭") {
						top = i
					}
				}
				assert.Greater(t, y, top+1, "below the first row of the box")
			})
			t.Run("every column of a long unbroken line", func(t *testing.T) {
				m := openComments(t, w)
				deliverAll(m, send(m, "c"))
				for range 120 {
					typeAll(m, "x")
					before, _, _ := cursorAt(t, m)
					assert.True(t, strings.HasSuffix(before, "x") || strings.HasSuffix(before, "│"), "an x, or the start of the wrapped row: "+before)
				}
			})
			t.Run("reply box", func(t *testing.T) {
				m := openComments(t, w)
				deliverAll(m, send(m, "r"))
				typeAll(m, "re")
				before, _, _ := cursorAt(t, m)
				assert.True(t, strings.HasSuffix(before, "│re"), before)
			})
			t.Run("edit box", func(t *testing.T) {
				m := openComments(t, w)
				deliverAll(m, send(m, "j"))
				deliverAll(m, send(m, "j"))
				deliverAll(m, send(m, "e"))
				before, _, _ := cursorAt(t, m)
				assert.True(t, strings.HasSuffix(before, "│a draft"), before)
			})
		})
	}
}

func TestNoCursorOnTheFrameOnceTheCommentBoxIsClosed(t *testing.T) {
	m := openComments(t, 160)
	deliverAll(m, send(m, "c"))
	require.NotNil(t, m.View().Cursor)
	deliverAll(m, send(m, "esc"))
	assert.Nil(t, m.View().Cursor)
}
