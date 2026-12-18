package dialog_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

type sent struct{ title string }

func open() common.Overlay {
	f := form.New("t", field.NewInput(tuitest.PlainTheme(), field.Options{Name: "title"}))
	return dialog.New("New", f, func(v map[string]string) tea.Msg { return sent{v["title"]} })
}

func feed(o common.Overlay, msgs ...tea.Msg) (common.Overlay, common.Action) {
	var act common.Action
	for _, m := range msgs {
		o, act = o.Update(m)
	}
	return o, act
}

func TestWhileTheFormIsEditedTheDialogStaysOpenAndAsksForNoCommandWhenTheFormGaveNone(t *testing.T) {
	_, act := feed(open(), tuitest.Key('a'))
	assert.False(t, act.Close)
	assert.Nil(t, act.Msg)
	assert.Nil(t, act.Cmd, "the form's nil command is passed on as nil")
}

func TestAPasteGivesTheFormsCommandToTheFrameUntouched(t *testing.T) {
	_, act := feed(open(), tea.PasteMsg{Content: "x"})
	assert.False(t, act.Close)
	assert.Nil(t, act.Msg)
}

func TestSendingClosesTheDialogWithTheMessageOfTheValues(t *testing.T) {
	_, act := feed(open(), tuitest.Key('a'), tuitest.Key('b'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.True(t, act.Close)
	assert.Equal(t, sent{"ab"}, act.Msg)
	assert.Nil(t, act.Cmd, "the outcome is read from the form, not from its command")
}

func TestCancellingClosesTheDialogWithoutAMessage(t *testing.T) {
	_, act := feed(open(), tuitest.Key('a'), tuitest.Key(tea.KeyEscape))
	assert.True(t, act.Close)
	assert.Nil(t, act.Msg)
	assert.Nil(t, act.Cmd)
}
