package artifact

import "strings"

const (
	// maxDiffLines is the size over which a new version detaches every comment instead of being diffed.
	maxDiffLines = 20000
	// maxDiffCells bounds the table of the changed middle of two versions, so a rewrite cannot use much memory.
	maxDiffCells = 9_000_000
)

// splitLines is the lines of a text; a final newline does not start another line.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// Remap says where the lines from..to (1-based, inclusive) of one version are in the next, and false when any of
// them changed.
type Remap func(from, to int) (int, int, bool)

func detached(int, int) (int, int, bool) { return 0, 0, false }

// diffLines maps each line of before that is unchanged in after to its number there (0 for a changed line).
func diffLines(before, after []string) []int {
	out := make([]int, len(before))
	if len(before) > maxDiffLines || len(after) > maxDiffLines {
		return out
	}
	lo := 0
	for lo < len(before) && lo < len(after) && before[lo] == after[lo] {
		out[lo] = lo + 1
		lo++
	}
	hb, ha := len(before), len(after)
	for hb > lo && ha > lo && before[hb-1] == after[ha-1] {
		hb--
		ha--
		out[hb] = ha + 1
	}
	n, m := hb-lo, ha-lo
	if n == 0 || m == 0 || (n+1)*(m+1) > maxDiffCells {
		return out
	}
	w := m + 1
	table := make([]int32, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case before[lo+i] == after[lo+j]:
				table[i*w+j] = table[(i+1)*w+j+1] + 1
			case table[(i+1)*w+j] >= table[i*w+j+1]:
				table[i*w+j] = table[(i+1)*w+j]
			default:
				table[i*w+j] = table[i*w+j+1]
			}
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case before[lo+i] == after[lo+j]:
			out[lo+i] = lo + j + 1
			i++
			j++
		case table[(i+1)*w+j] >= table[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// remapBetween is the Remap from one text to the next.
func remapBetween(before, after string) Remap {
	mapped := diffLines(splitLines(before), splitLines(after))
	return func(from, to int) (int, int, bool) {
		if from < 1 || to < from || to > len(mapped) {
			return 0, 0, false
		}
		for l := from; l <= to; l++ {
			if mapped[l-1] == 0 {
				return 0, 0, false
			}
		}
		return mapped[from-1], mapped[to-1], true
	}
}
