package commentdlg_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/dialogs/commentdlg"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestSendStartsTheReasonWithTheTextGiven(t *testing.T) {
	v := ansi.Strip(commentdlg.Send(tuitest.PlainTheme(), "t1", "a.go:2 needs a test").View(tuitest.PlainTheme()))
	assert.Contains(t, v, "a.go:2 needs a test")
}

func TestSendWithNoTextStartsTheReasonEmpty(t *testing.T) {
	v := ansi.Strip(commentdlg.Send(tuitest.PlainTheme(), "t1").View(tuitest.PlainTheme()))
	assert.NotContains(t, v, "a.go")
}
