package main

import (
	"io"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

const briefReasonCut = 160

// printLinked prints the linked: block of work show: the goal and parents, then the after items.
func printLinked(out io.Writer, shown api.WorkShowResponse, brief bool) {
	if len(shown.Linked) == 0 && len(shown.LinkedMore) == 0 {
		return
	}
	printf(out, "linked:\n")
	for _, l := range shown.Linked {
		it := l.Item
		if l.Unreadable {
			printf(out, "  %s %s\n", l.Relation, it.ID)
			continue
		}
		printf(out, "  %s %s (%s): %s\n", l.Relation, it.ID, it.Status, oneLine(it.Title))
		if it.CloseReason != "" {
			if brief {
				printf(out, "    close reason: %s\n", cutRunes(oneLine(strings.SplitN(it.CloseReason, "\n", 2)[0]), briefReasonCut))
			} else {
				printIndentedBlock(out, "close reason:", strings.Split(it.CloseReason, "\n"), false)
			}
		}
		if brief {
			if l.NoteCount > 0 {
				printf(out, "    notes: %d (utena work show %s)\n", l.NoteCount, it.ID)
			}
			if len(l.Artifacts) > 0 {
				names := make([]string, len(l.Artifacts))
				for i, a := range l.Artifacts {
					names[i] = a.Name
				}
				printf(out, "    artifacts: %s\n", strings.Join(names, ", "))
			}
			continue
		}
		if len(it.Links) > 0 {
			printf(out, "    links:\n")
			for _, link := range it.Links {
				printf(out, "      %s\n", oneLine(link))
			}
		}
		if lines := api.NoteLines(it.Notes); len(lines) > 0 {
			printIndentedBlock(out, "notes:", lines, true)
		}
		for _, a := range l.Artifacts {
			printf(out, "    artifacts: %s@%d   utena artifact get %s %s\n", a.Name, a.Version, it.ID, a.Name)
		}
	}
	if n := len(shown.LinkedMore); n > 0 {
		printf(out, "  %d more: %s\n", n, strings.Join(prefixAll("utena work show ", shown.LinkedMore), "; "))
	}
}

func printIndentedBlock(out io.Writer, head string, lines []string, numbered bool) {
	printf(out, "    %s\n", head)
	for i, line := range lines {
		if numbered {
			printf(out, "      %d. %s\n", i+1, line)
		} else {
			printf(out, "      %s\n", line)
		}
	}
}

func prefixAll(prefix string, ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = prefix + id
	}
	return out
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
}

func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
