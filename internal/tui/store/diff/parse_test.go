package diff_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/diff"
)

const gitDiff = `diff --git a/a.go b/a.go
index 111..222 100644
--- a/a.go
+++ b/a.go
@@ -1,3 +1,4 @@ func main
 one
-two
+TWO
+two and a half
 three
@@ -10 +11 @@
-- not a header
+++ not a header either
diff --git a/img.png b/img.png
Binary files a/img.png and b/img.png differ
diff --git a/old.txt b/old.txt
deleted file mode 100644
--- a/old.txt
+++ /dev/null
@@ -1,2 +0,0 @@
-x
-y
\ No newline at end of file
`

func TestParseReadsFilesHunksAndLinesWithTheirNumbers(t *testing.T) {
	files := diff.Parse(gitDiff)
	require.Len(t, files, 3)
	assert.Equal(t, "a.go", files[0].Path)
	require.Len(t, files[0].Hunks, 2)
	assert.Equal(t, "@@ -1,3 +1,4 @@ func main", files[0].Hunks[0].Header)
	assert.Equal(t, []diff.Line{
		{Kind: diff.Context, Old: 1, New: 1, At: 6, Text: "one"},
		{Kind: diff.Del, Old: 2, At: 7, Text: "two"},
		{Kind: diff.Add, New: 2, At: 8, Text: "TWO"},
		{Kind: diff.Add, New: 3, At: 9, Text: "two and a half"},
		{Kind: diff.Context, Old: 3, New: 4, At: 10, Text: "three"},
	}, files[0].Hunks[0].Lines)
	a, r := files[0].Counts()
	assert.Equal(t, 3, a)
	assert.Equal(t, 2, r)
}

func TestALineThatLooksLikeAHeaderInsideAHunkIsALine(t *testing.T) {
	h := diff.Parse(gitDiff)[0].Hunks[1]
	assert.Equal(t, []diff.Line{
		{Kind: diff.Del, Old: 10, At: 12, Text: "- not a header"},
		{Kind: diff.Add, New: 11, At: 13, Text: "++ not a header either"},
	}, h.Lines)
}

func TestABinaryFileHasNoHunks(t *testing.T) {
	f := diff.Parse(gitDiff)[1]
	assert.Equal(t, "img.png", f.Path)
	assert.True(t, f.Binary)
	assert.Empty(t, f.Hunks)
}

func TestADeletedFileIsNamedByItsOldPathAndNoNewlineMarkersAreSkipped(t *testing.T) {
	f := diff.Parse(gitDiff)[2]
	assert.Equal(t, "old.txt", f.Path)
	require.Len(t, f.Hunks, 1)
	assert.Len(t, f.Hunks[0].Lines, 2)
}

func TestAPlainUnifiedDiffWithTwoFilesIsTwoFiles(t *testing.T) {
	files := diff.Parse("--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n--- a/y\n+++ b/y\n@@ -1 +1 @@\n-c\n+d\n")
	require.Len(t, files, 2)
	assert.Equal(t, "x", files[0].Path)
	assert.Equal(t, "y", files[1].Path)
}

func TestANewFileIsNamedByItsNewPathAndItsLinesAreAdded(t *testing.T) {
	files := diff.Parse("diff --git a/r/n.txt b/r/n.txt\nnew file mode 100644\nindex 0000000..e69de29\n--- /dev/null\n+++ b/r/n.txt\n@@ -0,0 +1,2 @@\n+a\n+b\n")
	require.Len(t, files, 1)
	assert.Equal(t, "r/n.txt", files[0].Path)
	assert.Equal(t, []diff.Line{{Kind: diff.Add, New: 1, At: 7, Text: "a"}, {Kind: diff.Add, New: 2, At: 8, Text: "b"}}, files[0].Hunks[0].Lines)
}

func TestNothingIsNoFiles(t *testing.T) {
	assert.Empty(t, diff.Parse(""))
	assert.Empty(t, diff.Parse("not a diff\n"))
}

func TestParseHeaderReadsTheBaseAndHeadTheCaptureWrites(t *testing.T) {
	h := diff.ParseHeader("# utena-diff\n# repo: utena\n# base: origin/next abc1234 (merge-base)\n# head: def5678\ndiff --git a/a b/a\n# head: no\n")
	assert.Equal(t, diff.Header{Base: "origin/next abc1234", Head: "def5678"}, h)
	assert.Equal(t, diff.Header{}, diff.ParseHeader(gitDiff))
}

func TestEveryHunkAndLineKnowsItsLineOfTheText(t *testing.T) {
	text := gitDiff
	files := diff.Parse(text)
	rows := strings.Split(text, "\n")
	var hunks, lines int
	for _, f := range files {
		for _, h := range f.Hunks {
			hunks++
			assert.Equal(t, h.Header, rows[h.At-1])
			for _, l := range h.Lines {
				lines++
				want := l.Text
				switch l.Kind {
				case diff.Add:
					want = "+" + want
				case diff.Del:
					want = "-" + want
				default:
					want = " " + want
				}
				assert.Equal(t, want, rows[l.At-1])
			}
		}
	}
	assert.Equal(t, 3, hunks)
	assert.Equal(t, 9, lines)
}

func TestLineNumbersOfTheTextRunAcrossFiles(t *testing.T) {
	files := diff.Parse("--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n--- a/y\n+++ b/y\n@@ -1 +1 @@\n-c\n+d\n")
	require.Len(t, files, 2)
	assert.Equal(t, 3, files[0].Hunks[0].At)
	assert.Equal(t, 4, files[0].Hunks[0].Lines[0].At)
	assert.Equal(t, 8, files[1].Hunks[0].At)
	assert.Equal(t, 10, files[1].Hunks[0].Lines[1].At)
}

func TestBefore_CountsTheUnchangedLinesAboveAHunk(t *testing.T) {
	for header, want := range map[string]int{"@@ -5 +5 @@": 4, "@@ -1,3 +1,4 @@": 0, "@@ -3,0 +4,2 @@": 3, "garbage": 0} {
		assert.Equal(t, want, diff.Before(diff.Hunk{Header: header}), header)
	}
}

func TestGap_CountsTheUnchangedLinesBetweenTwoHunks(t *testing.T) {
	h := func(s string) diff.Hunk { return diff.Hunk{Header: s} }
	assert.Equal(t, 36, diff.Gap(h("@@ -1,4 +1,4 @@"), h("@@ -41,3 +41,3 @@")))
	assert.Equal(t, 1, diff.Gap(h("@@ -1,2 +1,2 @@"), h("@@ -4 +4 @@")))
	assert.Equal(t, 5, diff.Gap(h("@@ -3,0 +4,2 @@"), h("@@ -9,2 +11,2 @@")), "a hunk that only adds names the line before it")
	assert.Zero(t, diff.Gap(h("@@ -1,2 +1,2 @@"), h("@@ -3 +3 @@")))
	assert.Zero(t, diff.Gap(h("junk"), h("@@ -3 +3 @@")))
}
