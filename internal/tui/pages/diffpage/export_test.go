package diffpage

import "github.com/eleonorayaya/utena/internal/tui/common"

// Tint is the band behind added and removed lines, for the tests.
var Tint = tint

// Recess is the background of the empty side of a side-by-side row, for the tests.
var Recess = recess

// DrawnCount is how many rows of the page are drawn.
func DrawnCount(p common.Page) int {
	n := 0
	for _, r := range p.(*Page).drawn {
		if r != "" {
			n++
		}
	}
	return n
}
