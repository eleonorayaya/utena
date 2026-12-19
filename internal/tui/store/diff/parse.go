// Package diff is the store of the pull request diffs of work items, and the parser of a unified diff. It
// imports api, nothing from internal/tui.
package diff

import (
	"strconv"
	"strings"
)

// Kind is what a line of a hunk does.
type Kind int

const (
	Context Kind = iota
	Add
	Del
)

// Line is one line of a hunk, without its leading space, plus or minus. Old is its line number in the old file
// and New in the new one; 0 where the line is not in that file. At is its line in the text that was parsed,
// counting from 1, which is the line a comment on the artifact names.
type Line struct {
	Kind     Kind
	Old, New int
	At       int
	Text     string
}

// Hunk is one @@ block.
type Hunk struct {
	Header string // the line as written, "@@ -1,3 +1,4 @@ func"
	At     int    // the line of the header in the text that was parsed, counting from 1
	Lines  []Line
}

// File is the change to one file. Path is its name in the new version, or in the old one when it was deleted.
type File struct {
	Path   string
	Binary bool
	Hunks  []Hunk
}

// Counts are the added and the removed lines of the file.
func (f File) Counts() (added, removed int) {
	for _, h := range f.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case Add:
				added++
			case Del:
				removed++
			}
		}
	}
	return added, removed
}

// Header is what the capture writes above the diff: "# base: BRANCH SHA (merge-base)" and "# head: SHA".
type Header struct{ Base, Head string }

// ParseHeader reads the comment lines at the top of a diff artifact; without them both fields are empty.
func ParseHeader(text string) Header {
	var h Header
	for _, ln := range strings.Split(text, "\n") {
		if !strings.HasPrefix(ln, "#") {
			break
		}
		if v, ok := strings.CutPrefix(ln, "# base: "); ok {
			h.Base = strings.TrimSuffix(strings.TrimSpace(v), " (merge-base)")
		} else if v, ok := strings.CutPrefix(ln, "# head: "); ok {
			h.Head = strings.TrimSpace(v)
		}
	}
	return h
}

// Parse reads a unified diff, in git's form or the plain one. Text it does not understand is skipped.
func Parse(text string) []File {
	var files []File
	var cur *File
	var hunk *Hunk
	var old, new, oldLeft, newLeft int
	start := func() *File {
		files = append(files, File{})
		cur, hunk = &files[len(files)-1], nil
		return cur
	}
	flush := func() {
		if hunk != nil && cur != nil {
			cur.Hunks = append(cur.Hunks, *hunk)
		}
		hunk = nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		ln := strings.TrimSuffix(lines[i], "\r")
		if hunk != nil && (oldLeft > 0 || newLeft > 0) {
			// Inside a hunk the counts decide what a line is, so a removed line that reads "-- x" is not a header.
			switch {
			case strings.HasPrefix(ln, "\\"):
			case strings.HasPrefix(ln, "+"):
				hunk.Lines = append(hunk.Lines, Line{Kind: Add, New: new, At: i + 1, Text: ln[1:]})
				new++
				newLeft--
			case strings.HasPrefix(ln, "-"):
				hunk.Lines = append(hunk.Lines, Line{Kind: Del, Old: old, At: i + 1, Text: ln[1:]})
				old++
				oldLeft--
			default:
				hunk.Lines = append(hunk.Lines, Line{Kind: Context, Old: old, New: new, At: i + 1, Text: strings.TrimPrefix(ln, " ")})
				old, new = old+1, new+1
				oldLeft, newLeft = oldLeft-1, newLeft-1
			}
			continue
		}
		switch {
		case strings.HasPrefix(ln, "diff --git "):
			flush()
			start().Path = gitPath(strings.TrimPrefix(ln, "diff --git "))
		case strings.HasPrefix(ln, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ "):
			flush()
			if cur == nil || len(cur.Hunks) > 0 {
				start()
			}
			oldName, newName := stripPrefix(ln[4:], "a/"), stripPrefix(lines[i+1][4:], "b/")
			cur.Path = newName
			if newName == "" {
				cur.Path = oldName
			}
			i++
		case strings.HasPrefix(ln, "@@ ") && cur != nil:
			flush()
			var ok bool
			if old, oldLeft, new, newLeft, ok = hunkRange(ln); ok {
				hunk = &Hunk{Header: ln, At: i + 1}
			}
		case strings.HasPrefix(ln, "Binary files ") || strings.HasPrefix(ln, "GIT binary patch"):
			if cur != nil {
				cur.Binary = true
			}
		}
	}
	flush()
	return files
}

// stripPrefix is a path of a --- or +++ line without its a/ or b/, and "" for /dev/null.
func stripPrefix(p, prefix string) string {
	p, _, _ = strings.Cut(p, "\t")
	if p == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(p, prefix)
}

// gitPath is the file of a "diff --git a/X b/X" line (the part after "diff --git "); the --- and +++ lines that
// follow it replace it when there are any.
func gitPath(s string) string {
	if _, b, ok := strings.Cut(s, " b/"); ok {
		return b
	}
	return s
}

// Before is how many unchanged lines lie above h, which the diff leaves out; 0 when its header can't be read.
func Before(h Hunk) int {
	o, n, _, _, ok := hunkRange(h.Header)
	if !ok {
		return 0
	}
	if n == 0 { // a hunk of 0 lines names the line before it
		return o
	}
	return max(o-1, 0)
}

// Gap is how many unchanged lines lie between the end of prev and the start of next, which the diff leaves out; 0
// when either header can't be read or the hunks touch.
func Gap(prev, next Hunk) int {
	o1, n1, _, _, ok1 := hunkRange(prev.Header)
	o2, n2, _, _, ok2 := hunkRange(next.Header)
	if !ok1 || !ok2 {
		return 0
	}
	first := func(start, n int) int { // a hunk of 0 lines names the line before it
		if n == 0 {
			return start + 1
		}
		return start
	}
	return max(first(o2, n2)-first(o1, n1)-n1, 0)
}

// hunkRange reads "@@ -OLD[,N] +NEW[,N] @@".
func hunkRange(h string) (old, oldN, new, newN int, ok bool) {
	f := strings.Fields(h)
	if len(f) < 3 || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return 0, 0, 0, 0, false
	}
	var ok1, ok2 bool
	old, oldN, ok1 = span(f[1][1:])
	new, newN, ok2 = span(f[2][1:])
	return old, oldN, new, newN, ok1 && ok2
}

func span(s string) (start, n int, ok bool) {
	a, b, hasN := strings.Cut(s, ",")
	start, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, false
	}
	if !hasN {
		return start, 1, true
	}
	n, err = strconv.Atoi(b)
	return start, n, err == nil
}
