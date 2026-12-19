package readerpage

import (
	"hash/fnv"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// unit is what the cursor lands on: source lines from..to and the rows they are drawn as. A unit is one source line
// where the rendered rows can be matched to the lines, and a whole block where they cannot.
type unit struct {
	from, to int
	rows     []string
	gap      bool // the end of a block: a blank row follows, unless it is the last
}

// unitKey is what the units were built for.
type unitKey struct {
	version, width int
	markdown       bool
	style          string
	body           uint64 // a hash of the text
}

// block is the source lines from..to of one top-level markdown block; inner is the part of a fenced code block
// between its fences, or from 0 for any other block.
type block struct {
	from, to       int
	innerFrom, end int
	items          [][2]int // the source lines of each item of a list
}

// units are the units of the version on the page, drawn width cells wide.
func (p *Page) units(src []string, width int) []unit {
	h := fnv.New64a()
	for _, l := range src {
		_, _ = h.Write([]byte(l + "\n"))
	}
	k := unitKey{p.version, width, p.markdown(), p.styleName(), h.Sum64()}
	if p.cache.key == k && p.cache.units != nil {
		return p.cache.units
	}
	var us []unit
	if k.markdown {
		us = p.markdownUnits(src, width)
	} else {
		for i, l := range src {
			us = append(us, unit{from: i + 1, to: i + 1, rows: strings.Split(ansi.Wrap(l, width, ""), "\n")})
		}
	}
	p.cache.key, p.cache.units = k, us
	return us
}

// markdownUnits renders each top-level block on its own and matches its rows to its source lines.
func (p *Page) markdownUnits(src []string, width int) []unit {
	var us []unit
	for _, b := range blocksOf(src) {
		rows := p.renderRows(strings.Join(src[b.from-1:b.to], "\n"), width)
		start := len(us)
		switch {
		case b.innerFrom > 0 && b.innerFrom <= b.end && len(rows) == b.end-b.innerFrom+1:
			for i, r := range rows {
				us = append(us, unit{from: b.innerFrom + i, to: b.innerFrom + i, rows: []string{r}})
			}
		case b.items != nil && p.itemUnits(src, b, rows, width, &us):
		default:
			us = append(us, unit{from: b.from, to: b.to, rows: rows})
		}
		if len(us) > start {
			us[len(us)-1].gap = true
		}
	}
	return us
}

// itemUnits gives each item of a list the rows it is drawn in, when they can be told: every item is drawn on its
// own to count its rows, and the counts must add up to the rows of the whole list, apart from blank rows between
// items. It reports false, and adds nothing, when they do not.
func (p *Page) itemUnits(src []string, b block, rows []string, width int, us *[]unit) bool {
	var got []unit
	pos := 0
	for _, it := range b.items {
		n := len(p.renderRows(strings.Join(src[it[0]-1:it[1]], "\n"), width))
		if pos+n > len(rows) {
			return false
		}
		got = append(got, unit{from: it[0], to: it[1], rows: rows[pos : pos+n]})
		pos += n
		for pos < len(rows) && strings.TrimSpace(ansi.Strip(rows[pos])) == "" {
			pos++
		}
	}
	if pos != len(rows) {
		return false
	}
	*us = append(*us, got...)
	return true
}

// renderRows is the markdown drawn width cells wide, as rows with no blank ones at either end.
func (p *Page) renderRows(md string, width int) []string {
	rows := strings.Split(p.render(md, width), "\n")
	blank := func(s string) bool { return strings.TrimSpace(ansi.Strip(s)) == "" }
	for len(rows) > 1 && blank(rows[0]) {
		rows = rows[1:]
	}
	for len(rows) > 1 && blank(rows[len(rows)-1]) {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// blocksOf is the top-level blocks of the markdown source, with the source lines each covers, from 1.
func blocksOf(src []string) []block {
	data := []byte(strings.Join(src, "\n"))
	starts := make([]int, len(src))
	for i, off := 0, 0; i < len(src); i++ {
		starts[i] = off
		off += len(src[i]) + 1
	}
	lineOf := func(off int) int { return sort.SearchInts(starts, off+1) } // the 1-based line holding byte off
	doc := fenceParser.Parse(text.NewReader(data))
	// extent is the source lines node n covers, and for a fenced code block the lines between its fences.
	extent := func(n ast.Node) (lo, hi int, fenced *block) {
		see := func(l int) {
			if l < 1 {
				return
			}
			if lo == 0 || l < lo {
				lo = l
			}
			hi = max(hi, l)
		}
		_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			if t, ok := c.(*ast.Text); ok {
				see(lineOf(t.Segment.Start))
				see(lineOf(max(t.Segment.Stop-1, t.Segment.Start)))
			}
			if f, ok := c.(*ast.FencedCodeBlock); ok && f.Lines().Len() > 0 {
				first := lineOf(f.Lines().At(0).Start)
				last := lineOf(max(f.Lines().At(f.Lines().Len()-1).Stop-1, f.Lines().At(0).Start))
				see(first - 1)
				if last < len(src) && isFence(src[last]) {
					see(last + 1)
				}
				if c == n {
					fenced = &block{innerFrom: first, end: last}
				}
			}
			if c.Type() == ast.TypeBlock {
				for i := 0; i < c.Lines().Len(); i++ {
					s := c.Lines().At(i)
					see(lineOf(s.Start))
					see(lineOf(max(s.Stop-1, s.Start)))
				}
			}
			return ast.WalkContinue, nil
		})
		return lo, hi, fenced
	}
	var out []block
	prevEnd := 0
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		lo, hi, fenced := extent(n)
		b := block{from: lo, to: hi}
		switch n.(type) {
		case *ast.List:
			for it := n.FirstChild(); it != nil; it = it.NextSibling() {
				if a, z, _ := extent(it); a > 0 {
					b.items = append(b.items, [2]int{a, z})
				}
			}
		case *ast.FencedCodeBlock:
			if fenced != nil {
				b.innerFrom, b.end = fenced.innerFrom, fenced.end
			}
		case *ast.Heading:
			if hi < len(src) && !strings.HasPrefix(strings.TrimLeft(src[lo-1], " "), "#") && isUnderline(src[hi]) {
				b.to = hi + 1
			}
		}
		if lo == 0 { // a thematic break has no text: it is the next line with something on it
			for l := prevEnd + 1; l <= len(src); l++ {
				if strings.TrimSpace(src[l-1]) != "" {
					b.from, b.to = l, l
					break
				}
			}
			if b.from == 0 {
				continue
			}
		}
		if b.from <= prevEnd || b.from < 1 {
			continue
		}
		prevEnd = b.to
		out = append(out, b)
	}
	return out
}

// isFence reports whether the line is a fence, as a closing one is: three or more marks after any quote marks.
func isFence(line string) bool {
	line = strings.TrimLeft(line, " >")
	return strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")
}

// isUnderline reports whether the line is the underline of a setext heading.
func isUnderline(line string) bool {
	s := strings.TrimSpace(line)
	return s != "" && (strings.Trim(s, "=") == "" || strings.Trim(s, "-") == "")
}

// unitAt is the index of the unit that source line n belongs to: the one it is in, or the last one before it.
func unitAt(us []unit, n int) int {
	return max(sort.Search(len(us), func(i int) bool { return us[i].from > n })-1, 0)
}

// span widens lines lo..hi to whole units.
func span(us []unit, lo, hi int) (int, int) {
	if len(us) == 0 {
		return lo, hi
	}
	return us[unitAt(us, lo)].from, us[unitAt(us, hi)].to
}
