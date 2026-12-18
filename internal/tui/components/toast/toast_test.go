package toast_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/toast"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// host runs the toast line as a program, given a toasts store that was sent the toasts.
func host(th *theme.Theme, ts ...toasts.Toast) *tuitest.Host {
	var m toast.Model
	var s toasts.Store
	for _, n := range ts {
		s, _ = s.Update(n)
	}
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			m, cmd = m.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return m.View(t, s) },
	}
}

func text(t *testing.T, width int, ts ...toasts.Toast) string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), ts...), width, 4).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(h.Frame())
}

func TestAFailureShowsTheTextThenTheReasonAfterAColon(t *testing.T) {
	got := text(t, 80, toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("the server is not reachable")})
	assert.Equal(t, "Could not approve ut-1: the server is not reachable", strings.TrimSpace(got))
}

func TestTheBandIsCentredWithOneCellOfBandEachSide(t *testing.T) {
	got := text(t, 40, toasts.Toast{Text: "Could not approve Fix it", Err: errors.New("down")})
	line := "Could not approve Fix it: down"
	pad := (40 - len(line) - 2) / 2
	assert.Equal(t, strings.Repeat(" ", pad)+" "+line, strings.TrimRight(got, " "))
}

func TestTheBandIsOnTheRaisedBackground(t *testing.T) {
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, toasts.Toast{Text: "Could not approve x", Err: errors.New("down")}), 60, 4).(*tuitest.Host)
	require.True(t, ok)
	bg := th.Fg(theme.RoleError).Background(th.Color(theme.RoleBgRaised)).Render(": down")
	assert.Contains(t, h.Frame(), bg)
}

func TestFailuresThatFitAreListedOnTheLine(t *testing.T) {
	boom := errors.New("refused")
	got := text(t, 80, toasts.Toast{Text: "Could not approve ut-1", Err: boom}, toasts.Toast{Text: "Could not approve ut-2", Err: boom})
	assert.Equal(t, "Could not approve ut-1: refused  Could not approve ut-2: refused", strings.TrimSpace(got))
}

func TestFailuresThatDoNotFitAreCountedWithTheFirst(t *testing.T) {
	boom := errors.New("refused")
	got := text(t, 60, toasts.Toast{Text: "Could not approve ut-1", Err: boom}, toasts.Toast{Text: "Could not approve ut-2", Err: boom}, toasts.Toast{Text: "Could not approve ut-3", Err: boom})
	assert.Equal(t, "3 failed: Could not approve ut-1: refused", strings.TrimSpace(got))
}

func TestTheTextIsInTheTextRoleAndTheReasonInTheErrorRole(t *testing.T) {
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("down")}), 80, 4).(*tuitest.Host)
	require.True(t, ok)
	assert.Contains(t, h.Frame(), th.Fg(theme.RoleText).Background(th.Color(theme.RoleBgRaised)).Render(" Could not approve ut-1"))
	assert.Contains(t, h.Frame(), th.Fg(theme.RoleError).Background(th.Color(theme.RoleBgRaised)).Render(": down"))
}

func TestTheNewestToastIsShownAndNothingWithoutOne(t *testing.T) {
	assert.Equal(t, "", text(t, 80))
	assert.Equal(t, "Approved ut-2", strings.TrimSpace(text(t, 80, toasts.Toast{Text: "Approved ut-1"}, toasts.Toast{Text: "Approved ut-2"})))
}

func TestALongToastIsCutToTheWidth(t *testing.T) {
	got := text(t, 20, toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("boom")})
	assert.LessOrEqual(t, ansi.StringWidth(got), 20)
}
