package readerpage

// CountDiffs makes the page count its runs of the line diff in n.
func (p *Page) CountDiffs(n *int) {
	p.markedFor = versionPair{}
	p.diff = func(old, cur []string) map[int]bool {
		*n++
		return lineDiff(old, cur)
	}
}
