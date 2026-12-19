package main

import (
	"io"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

// printBrief prints work brief: the item's header line, then the goal and parents and the after items in full.
func printBrief(out io.Writer, brief api.WorkBriefResponse) {
	printf(out, "%s\t%s\n", brief.Item.ID, brief.Item.Title)
	if len(brief.Linked) == 0 && len(brief.LinkedMore) == 0 {
		printf(out, "linked: -\n")
		return
	}
	printf(out, "linked:\n")
	for _, l := range brief.Linked {
		it := l.Item
		if l.Unreadable {
			printf(out, "  %s %s\n", l.Relation, it.ID)
			continue
		}
		printf(out, "  %s %s (%s): %s\n", l.Relation, it.ID, it.Status, oneLine(it.Title))
		printBody(out, "    ", "description", it.Description)
		printBody(out, "    ", "acceptance", it.Acceptance)
		if it.CloseReason != "" {
			printf(out, "    close reason:\n")
			for _, line := range strings.Split(it.CloseReason, "\n") {
				printf(out, "      %s\n", line)
			}
		}
		if len(it.Links) > 0 {
			printf(out, "    links:\n")
			for _, link := range it.Links {
				printf(out, "      %s\n", oneLine(link))
			}
		}
		if lines := api.NoteLines(it.Notes); len(lines) > 0 {
			printf(out, "    notes:\n")
			for i, line := range lines {
				printf(out, "      %d. %s\n", i+1, line)
			}
		}
		for _, a := range l.Artifacts {
			printf(out, "    artifacts: %s@%d   utena artifact get %s %s\n", a.Name, a.Version, it.ID, a.Name)
		}
	}
	if n := len(brief.LinkedMore); n > 0 {
		more := make([]string, n)
		for i, id := range brief.LinkedMore {
			more[i] = "utena work show " + id
		}
		printf(out, "  %d more: %s\n", n, strings.Join(more, "; "))
	}
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
}
