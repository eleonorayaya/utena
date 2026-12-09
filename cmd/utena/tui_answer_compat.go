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
	tuiAnswerRejected = "rejected"
	tuiSignOffTag     = "sign-off"
)

type tuiAnswerRecord struct{ Answer, Text, By string }

// tuiAnswerOf is the answer a closed item's reason carries ("approved", "changes: TEXT"): the
// server records no answer or answerer any more, so By is empty.
func tuiAnswerOf(it api.WorkItem) *tuiAnswerRecord {
	word, text, _ := strings.Cut(it.CloseReason, ": ")
	switch word {
	case tuiAnswerApproved, tuiAnswerChanges, tuiAnswerRejected:
		return &tuiAnswerRecord{Answer: word, Text: text}
	}
	return nil
}
