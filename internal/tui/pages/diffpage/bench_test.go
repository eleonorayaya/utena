package diffpage_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/pages/diffpage"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// goLines are lines of Go as a real diff has them: long ones that wrap, comments, strings, tabs.
var goLines = []string{
	"\t// rows lays the hunks of the selected file out as the rows of the viewport and notes the row each hunk starts at.",
	"\tfunc (p *Page) rows(ctx context.Context, name string, count int) (map[string][]highlight.Span, error) {",
	"\t\tif err := p.store.Fetch(ctx, \"diff-\"+name); err != nil && !errors.Is(err, context.Canceled) {",
	"\t\t\treturn nil, fmt.Errorf(\"read the diff of %s (version %d): %w\", name, count, err)",
	"\t\t}",
	"\t\tfor i, r := range wrap(text, w) { out = append(out, t.Fg(theme.RoleTextMuted).Render(r)); n += i * 2 }",
	"",
	"\tconst maxList = 6",
}

// bigDiff is a diff of n files of m lines each, in hunks of 40 lines with context between.
func bigDiff(n, m int) string {
	var b strings.Builder
	for f := 0; f < n; f++ {
		fmt.Fprintf(&b, "diff --git a/f%d.go b/f%d.go\n--- a/f%d.go\n+++ b/f%d.go\n", f, f, f, f)
		for h := 0; h*40 < m; h++ {
			fmt.Fprintf(&b, "@@ -%d,40 +%d,40 @@ func thing()\n", h*45+1, h*45+1)
			for i := 0; i < 40; i++ {
				l := goLines[(h*7+i)%len(goLines)]
				switch i % 5 {
				case 0, 1:
					b.WriteString("+" + l + "\n")
				case 2:
					b.WriteString("-" + l + "\n")
				default:
					b.WriteString(" " + l + "\n")
				}
			}
		}
	}
	return b.String()
}

func benchPage(b *testing.B, files, lines int) *frame {
	b.Helper()
	fk := diffs(map[string]string{"utena": bigDiff(files, lines)})
	d := diff.New(fk)
	f := &frame{d: &d, page: diffpage.New("t1", &d, tuitest.Theme())}
	f.send(tea.WindowSizeMsg{Width: 120, Height: 40})
	f.run(f.page.Init())
	return f
}

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "ctrl+d":
		return tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	}
	return tea.KeyPressMsg{Code: rune(s[0]), Text: s}
}

// A key press is an Update and a View; it has to stay under 16 ms on a 5k-line diff.
func BenchmarkKeyPress(b *testing.B) {
	for _, k := range []string{"j", "ctrl+d"} {
		b.Run(k, func(b *testing.B) {
			f := benchPage(b, 1, 5000)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				f.page, _ = f.page.Update(key(k))
				_ = f.page.View()
			}
		})
	}
}

// Switching file lays the new file out.
func BenchmarkSwitchFile(b *testing.B) {
	f := benchPage(b, 10, 500)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f.send(key("n"))
		f.send(key("p"))
		_ = f.page.View()
	}
}

// Opening a big file lays out all of it.
func BenchmarkOpenBigFile(b *testing.B) {
	f := benchPage(b, 1, 5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f.send(tea.WindowSizeMsg{Width: 120, Height: 40})
		_ = f.page.View()
	}
}
