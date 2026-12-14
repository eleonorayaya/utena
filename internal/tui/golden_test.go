package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

type goldenPage struct{}

func (goldenPage) Title() string { return "Today" }
func (goldenPage) Keys() KeyMap {
	a, b, c := Bind("n", "next", "n"), Bind("enter", "open", "enter"), Bind("a", "approve", "a")
	return PageKeys{Short: []key.Binding{a, b}, Full: [][]key.Binding{{a, b, c}}}
}
func (p goldenPage) Update(tea.Msg) (Page, tea.Cmd) { return p, nil }
func (goldenPage) View(c Context) string {
	return c.Theme.Fg(RoleText).Render(strings.Repeat("word ", 60)) + "\n" + c.Theme.Bold(RoleBrand).Render("Needs you")
}

// TestFrameGolden pins the frame's exact output (colours included) in both modes, four widths, with the page
// and with the ? overlay open. testdata/frame.golden was written by the frame before it was split into
// components; set UPDATE_GOLDEN=1 to write it again on purpose.
func TestFrameGolden(t *testing.T) {
	var out strings.Builder
	for _, dark := range []bool{false, true} {
		for _, w := range []int{46, 80, 120, 210} {
			for _, mode := range []string{"page", "help"} {
				m := New(Options{Root: goldenPage{}, Warning: "theme.json: 2 values ignored"})
				m.termDark = dark
				m.retheme()
				_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: 24})
				_, _ = m.Update(NeedMsg{N: 5})
				if mode == "help" {
					_, _ = m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
				}
				fmt.Fprintf(&out, "== dark=%v w=%d %s\n%s\n", dark, w, mode, m.render())
			}
		}
	}
	const path = "testdata/frame.golden"
	if os.Getenv("UPDATE_GOLDEN") != "" {
		require.NoError(t, os.WriteFile(path, []byte(out.String()), 0o600))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, string(want), out.String())
}
