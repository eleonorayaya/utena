package filetree_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/filetree"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func repos() []filetree.Repo {
	return []filetree.Repo{{Name: "utena", Files: []filetree.File{
		{Path: "internal/tui/a.go", Added: 3, Removed: 1, Comments: 2},
		{Path: "internal/tui/b.go", Added: 1},
		{Path: "README.md", Removed: 4},
	}}}
}

func sized(w, h int, r ...filetree.Repo) filetree.Model {
	m, _ := filetree.New().Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m.SetRepos(r)
}

func lines(m filetree.Model) []string {
	return strings.Split(ansi.Strip(m.View(tuitest.PlainTheme())), "\n")
}

func press(m filetree.Model, r rune) filetree.Model {
	m, _ = m.Update(tuitest.Key(r))
	return m
}

func TestRowsFoldDirectoriesAndShowCounts(t *testing.T) {
	assert.Equal(t, []string{
		"  internal/tui/",
		"▍  a.go                     ● 2 +3 −1",
		"   b.go                         +1 −0",
		"  README.md                     +0 −4",
	}, trimmed(lines(sized(37, 0, repos()...))))
}

func TestSeveralReposGetARepoRowWithTheirTotalAndASingleRepoDoesNot(t *testing.T) {
	two := sized(30, 0, filetree.Repo{Name: "a", Files: []filetree.File{{Path: "x", Added: 1}}}, filetree.Repo{Name: "b", Files: []filetree.File{{Path: "y", Removed: 2}}})
	assert.Equal(t, []string{"  a                      +1 −0", "▍  x                     +1 −0", "  b                      +0 −2", "   y                     +0 −2"}, trimmed(lines(two)))
}

func TestABlankRowSeparatesDirectories(t *testing.T) {
	m := sized(30, 0, filetree.Repo{Name: "r", Files: []filetree.File{{Path: "a/x.go"}, {Path: "b/y.go"}}})
	assert.Equal(t, []string{"  a/", "▍  x.go                  +0 −0", "", "  b/", "   y.go                  +0 −0"}, trimmed(lines(m)))
	m = press(m, 'j')
	pos, _ := m.Selected()
	assert.Equal(t, filetree.Pos{Repo: 0, File: 1}, pos, "the cursor skips the blank row")
}

func trimmed(in []string) []string {
	out := make([]string, len(in))
	for i, l := range in {
		out[i] = strings.TrimRight(l, " ")
	}
	return out
}

func TestADirectoryWithFilesAndADirectoryIsNotFolded(t *testing.T) {
	got := strings.Join(lines(sized(40, 0, filetree.Repo{Name: "r", Files: []filetree.File{{Path: "a/x.go"}, {Path: "a/b/y.go"}}})), "\n")
	assert.Contains(t, got, "a/\n")
	assert.Contains(t, got, "b/\n")
	assert.NotContains(t, got, "a/b/")
}

func TestJAndKMoveOverFilesOnly(t *testing.T) {
	m := sized(40, 0, repos()...)
	pos, ok := m.Selected()
	require.True(t, ok)
	assert.Equal(t, filetree.Pos{Repo: 0, File: 0}, pos)
	m = press(m, 'j')
	pos, _ = m.Selected()
	assert.Equal(t, filetree.Pos{Repo: 0, File: 1}, pos)
	m = press(press(m, 'j'), 'j')
	pos, _ = m.Selected()
	assert.Equal(t, filetree.Pos{Repo: 0, File: 2}, pos, "stops at the last file")
	m = press(m, 'k')
	pos, _ = m.Selected()
	assert.Equal(t, filetree.Pos{Repo: 0, File: 1}, pos)
}

func TestTheCursorCrossesRepos(t *testing.T) {
	m := sized(40, 0, filetree.Repo{Name: "a", Files: []filetree.File{{Path: "x"}}}, filetree.Repo{Name: "b", Files: []filetree.File{{Path: "y"}}})
	m = press(m, 'j')
	pos, _ := m.Selected()
	assert.Equal(t, filetree.Pos{Repo: 1, File: 0}, pos)
}

func TestSelectedMarksOnlyTheSelectedRow(t *testing.T) {
	m := press(sized(40, 0, repos()...), 'j')
	var marked []string
	for _, l := range lines(m) {
		if strings.HasPrefix(l, "▍") {
			marked = append(marked, strings.TrimSpace(l))
		}
	}
	require.Len(t, marked, 1)
	assert.Contains(t, marked[0], "b.go")
}

func TestSelectPutsTheCursorOnAFile(t *testing.T) {
	m := sized(40, 0, repos()...).Select(filetree.Pos{Repo: 0, File: 2})
	pos, _ := m.Selected()
	assert.Equal(t, filetree.Pos{Repo: 0, File: 2}, pos)
}

func TestSetReposKeepsTheFileByPath(t *testing.T) {
	m := press(sized(40, 0, repos()...), 'j')
	more := append([]filetree.Repo(nil), repos()...)
	more[0].Files = append([]filetree.File{{Path: "aaa.go"}}, more[0].Files...)
	pos, ok := m.SetRepos(more).Selected()
	require.True(t, ok)
	assert.Equal(t, filetree.Pos{Repo: 0, File: 2}, pos)
}

func TestNoFilesHasNoSelection(t *testing.T) {
	m := sized(40, 0)
	_, ok := m.Selected()
	assert.False(t, ok)
	assert.Equal(t, "", ansi.Strip(m.View(tuitest.PlainTheme())))
	_, ok = press(m, 'j').Selected()
	assert.False(t, ok)
}

func TestOnlyTheRowsThatFitAreDrawnAndTheCursorStaysInView(t *testing.T) {
	m := sized(40, 3, repos()...)
	assert.Len(t, lines(m), 3)
	m = press(press(m, 'j'), 'j')
	got := strings.Join(lines(m), "\n")
	assert.Len(t, lines(m), 3)
	assert.Contains(t, got, "README.md")
}

func TestARowIsCutToTheWidth(t *testing.T) {
	for _, l := range lines(sized(20, 0, repos()...)) {
		assert.LessOrEqual(t, ansi.StringWidth(l), 20)
	}
}

func TestRolesOfTheRowParts(t *testing.T) {
	th := tuitest.RoleTheme()
	frame := sized(60, 0, repos()...).View(th)
	tuitest.RequireFg(t, th, frame, theme.RoleAdded, "+3")
	tuitest.RequireFg(t, th, frame, theme.RoleRemoved, "−1")
	tuitest.RequireFg(t, th, frame, theme.RoleMark, "● 2")
	tuitest.RequireFg(t, th, frame, theme.RoleTextMuted, "internal/tui/")
	tuitest.RequireFg(t, th, frame, theme.RoleBrand, "▍")
}

func TestTheRepoRowOfSeveralReposIsBoldAndStrong(t *testing.T) {
	th := tuitest.RoleTheme()
	frame := sized(60, 0, filetree.Repo{Name: "alpha", Files: []filetree.File{{Path: "x"}}}, filetree.Repo{Name: "beta", Files: []filetree.File{{Path: "y"}}}).View(th)
	tuitest.RequireBold(t, th, frame, theme.RoleTextStrong, "alpha")
	tuitest.RequireBold(t, th, frame, theme.RoleTextStrong, "beta")
}

func TestNoBlankRowBetweenADirectoryAndItsFirstSubdirectory(t *testing.T) {
	m := sized(30, 0, filetree.Repo{Name: "r", Files: []filetree.File{{Path: "a/b/x.go"}, {Path: "a/c/y.go"}, {Path: "a/z.go"}}})
	assert.Equal(t, []string{"  a/", "   b/", "▍   x.go                 +0 −0", "", "   c/", "    y.go                 +0 −0", "   z.go                  +0 −0"}, trimmed(lines(m)))
}
