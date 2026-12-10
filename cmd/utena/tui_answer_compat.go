package main

import (
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
)

// The answer flow of the TUI is kept for the approval model (approve -> work approve, changes ->
// work send-back). The server no longer records an answer on a gate, so these stand in for the
// removed api types until that flow is rewired.
const (
	tuiAnswerApproved = "approved"
	tuiAnswerChanges  = "changes"
	tuiAnswerDone     = "done"
	tuiAnswerPause    = "pause"
)

type tuiAnswerRecord struct{ Answer, Text, By string }

// tuiAnswerOf is the answer a closed item's reason carries: work approve writes "approved by WHO" or
// "approved by WHO: TEXT". A send-back closes nothing, so it has no reason to read.
func tuiAnswerOf(it api.WorkItem) *tuiAnswerRecord {
	rest, ok := strings.CutPrefix(it.CloseReason, "approved by ")
	if !ok {
		return nil
	}
	who, text, _ := strings.Cut(rest, ": ")
	return &tuiAnswerRecord{Answer: tuiAnswerApproved, Text: text, By: who}
}
