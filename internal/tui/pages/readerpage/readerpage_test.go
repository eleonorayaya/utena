package readerpage_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/readerpage"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// reader plays the frame for the page: it turns the page's requests into store calls and gives the answers to the
// store and to the page.
type reader struct {
	t    *testing.T
	art  *artifacts.Store
	page common.Page
	sent []tea.Msg
}

func (r *reader) send(msg tea.Msg) {
	var cmd tea.Cmd
	r.page, cmd = r.page.Update(msg)
	r.run(cmd)
}

func (r *reader) run(cmd tea.Cmd) {
	for cmd != nil {
		out := cmd()
		var call tea.Cmd
		switch m := out.(type) {
		case artifacts.VersionsMsg:
			*r.art, call = r.art.Versions(m.Item, m.Name)
		case artifacts.ReadMsg:
			*r.art, call = r.art.Read(m.Item, m.Name, m.Version)
		case artifacts.VersionsListed, artifacts.BodyRead:
			*r.art, _ = r.art.Update(m)
			r.page, cmd = r.page.Update(m)
			continue
		default:
			r.sent = append(r.sent, out)
		}
		cmd = nil
		if call != nil {
			cmd = call
		}
	}
}

func (r *reader) text() string { return ansi.Strip(r.page.View()) }

func open(t *testing.T, name string, versions ...tuitest.Version) (*reader, *tuitest.FakeArtifacts) {
	return openIn(t, tuitest.PlainTheme(), 40, 8, name, versions...)
}

func openIn(t *testing.T, th *theme.Theme, width, height int, name string, versions ...tuitest.Version) (*reader, *tuitest.FakeArtifacts) {
	f := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": versions})
	a := artifacts.New(f)
	r := &reader{t: t, art: &a, page: readerpage.New("t1", name, &a, th)}
	r.run(r.page.Init())
	r.send(tea.WindowSizeMsg{Width: width, Height: height})
	return r, f
}

func lines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString("\n\n")
	}
	return b.String()
}

func TestTheLatestVersionOpensRenderedAsMarkdown(t *testing.T) {
	r, _ := open(t, "plan.md", tuitest.Version{Name: "plan.md", Body: "# Old"}, tuitest.Version{Name: "plan.md", Body: "# New heading\n\n- item"})
	got := r.text()
	assert.Contains(t, got, "v2 of 2")
	assert.Contains(t, got, "New heading")
	assert.Contains(t, got, "• item")
	assert.NotContains(t, got, "- item")
	assert.NotContains(t, got, "Old")
}

func TestBracketsSwitchTheVersion(t *testing.T) {
	r, f := open(t, "plan.md", tuitest.Version{Name: "plan.md", Body: "# Old"}, tuitest.Version{Name: "plan.md", Body: "# New"})
	r.send(tuitest.Key('['))
	assert.Contains(t, r.text(), "v1 of 2")
	assert.Contains(t, r.text(), "Old")
	r.send(tuitest.Key('['))
	assert.Contains(t, r.text(), "v1 of 2", "there is nothing older")
	r.send(tuitest.Key(']'))
	assert.Contains(t, r.text(), "New")
	assert.Equal(t, []string{"versions t1 plan.md", "read t1 plan.md 2", "read t1 plan.md 1"}, f.Calls(), "a version is read once")
}

func TestJKAndPageKeysScroll(t *testing.T) {
	r, _ := open(t, "long.txt", tuitest.Version{Name: "long.txt", Body: lines(60)})
	require.Contains(t, r.text(), "0%")
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('j'))
	assert.NotContains(t, r.text(), "0%")
	r.send(tea.KeyPressMsg{Code: tea.KeyPgDown})
	r.send(tuitest.Key('k'))
	got := r.text()
	assert.NotContains(t, got, " 0%")
	assert.LessOrEqual(t, len(strings.Split(got, "\n")), 8)
}

func TestEscReturns(t *testing.T) {
	r, _ := open(t, "a.txt", tuitest.Version{Name: "a.txt", Body: "hi"})
	r.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, r.sent)
}

func TestPlainTextIsShownAsItIs(t *testing.T) {
	r, _ := open(t, "a.txt", tuitest.Version{Name: "a.txt", Body: "# not a heading"})
	assert.Contains(t, r.text(), "# not a heading")
}

func TestBinaryIsNotShown(t *testing.T) {
	r, _ := open(t, "a.bin", tuitest.Version{Name: "a.bin", Body: "\xff\xfe"})
	assert.Contains(t, r.text(), "Not text (2 bytes).")
}
