package dialog_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func feed(o common.Overlay, msgs ...tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	for _, m := range msgs {
		o, cmd = o.Update(m)
	}
	return cmd
}

// messages runs a command the way the runtime does: a batch is its commands' messages.
func messages(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	if b, ok := cmd().(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, messages(c)...)
		}
		return out
	}
	return []tea.Msg{cmd()}
}

func TestWhileTheFormIsEditedTheDialogReturnsTheFormsCommandAndNilWhenItGaveNone(t *testing.T) {
	assert.Nil(t, feed(open(), tuitest.Key('a')), "the form's nil command is passed on as nil")
	assert.NotPanics(t, func() { feed(open(), tea.PasteMsg{Content: "x"}) })
}

func TestSendingClosesTheDialogAndSendsTheValues(t *testing.T) {
	got := messages(feed(open(), tuitest.Key('a'), tuitest.Key('b'), tea.KeyPressMsg{Code: tea.KeyEnter}))
	require.Len(t, got, 2)
	assert.Contains(t, got, common.CloseOverlayMsg{})
	assert.Contains(t, got, sent{"ab"})
}

func TestTheViewIsTitleFieldsAndTheRowOfKeysWithTheFirstFilled(t *testing.T) {
	f := form.New("t", field.NewInput(tuitest.PlainTheme(), field.Options{Name: "title", Label: "Title"})).WithLabels("Create", "Cancel")
	got := ansi.Strip(dialog.New("New", f, nil).View(tuitest.PlainTheme()))
	assert.Equal(t, "New\n\nTitle  INSERT\n▎ \n\n enter  Create    esc  normal mode", strings.ReplaceAll(got, " \n", "\n"), got)
}

func TestCancellingOnlyClosesTheDialog(t *testing.T) {
	got := messages(feed(open(), tuitest.Key('a'), tuitest.Key(tea.KeyEscape), tuitest.Key(tea.KeyEscape)))
	assert.Equal(t, []tea.Msg{common.CloseOverlayMsg{}}, got)
}
