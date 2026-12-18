package errline_test

import (
	"errors"
	"net"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/errline"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func view(w int, err error) string {
	s, _ := work.New(nil).Update(work.Listed{Err: err})
	var m errline.Model
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: 1})
	return ansi.Strip(m.View(tuitest.PlainTheme(), s))
}

func TestTheErrorAndRRetry(t *testing.T) {
	assert.Equal(t, "boom   r retry", view(40, errors.New("boom")))
}

func TestNoErrorAndOfflineDrawNothing(t *testing.T) {
	assert.Equal(t, "", view(40, nil))
	assert.Equal(t, "", view(40, &net.OpError{Op: "dial", Err: errors.New("refused")}))
}

func TestALongErrorIsCutToTheWidth(t *testing.T) {
	assert.Equal(t, 20, ansi.StringWidth(view(20, errors.New("a very long error that cannot fit"))))
}
