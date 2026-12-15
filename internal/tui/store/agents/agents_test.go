package agents_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var now = time.Date(2026, 12, 14, 9, 12, 0, 0, time.UTC)

var team = []agents.Agent{{Label: "ws.lead", State: "working"}, {Label: "ws.impl", State: "blocked"}, {Label: "ws.rev", State: "idle"}}

func storeHost(fake *tuitest.FakeAgents) *tuitest.Host {
	s := agents.New(agents.Options{Client: fake, Now: func() time.Time { return now }})
	return &tuitest.Host{
		Theme: tuitest.PlainTheme(),
		Start: func() tea.Cmd {
			var cmd tea.Cmd
			s, cmd = s.Init()
			return cmd
		},
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			if _, ok := msg.(agents.Msg); ok {
				s, cmd = s.Update(msg)
			}
			return cmd
		},
		Draw: func(*theme.Theme) string {
			st := s.State()
			p, flying := st.InFlight("ws.rev")
			return fmt.Sprintf("agents=%d blocked=%d flight=%v/%s", len(st.List()), len(agents.Blocked(st)), flying, agents.Verb(p.Action))
		},
	}
}

func TestInitReadsTheAgentsWithOneCallAndStartsThePoll(t *testing.T) {
	fake := &tuitest.FakeAgents{Agents: team}
	s := agents.New(agents.Options{Client: fake, PollEvery: time.Millisecond})
	s, cmd := s.Init()
	msgs := collect(cmd())
	assert.Equal(t, []string{"list"}, fake.Calls())
	for _, m := range msgs {
		s, _ = s.Update(m)
	}
	assert.Len(t, s.State().List(), 3)
	_, poll := hasMsg[agents.PollMsg](msgs)
	assert.True(t, poll)
}

func TestSelectors(t *testing.T) {
	s := agents.New(agents.Options{})
	s, _ = s.Update(agents.Snapshot{ReqID: 1, List: team})
	require.True(t, s.State().Loaded())
	b := agents.Blocked(s.State())
	require.Len(t, b, 1)
	assert.Equal(t, "ws.impl", b[0].Label)
	a, ok := agents.ByLabel(s.State(), "ws.rev")
	assert.True(t, ok)
	assert.Equal(t, "idle", a.State)
	_, ok = agents.ByLabel(s.State(), "nope")
	assert.False(t, ok)
}

func TestStopIsInFlightUntilTheServerAnswersThenTheListIsReadAgain(t *testing.T) {
	fake := &tuitest.FakeAgents{Agents: team, Hold: make(chan struct{})}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "agents=3 blocked=1 flight=false/")
	tm.Send(agents.Stop{Label: "ws.rev"})
	tuitest.WaitFrame(t, h, "agents=3 blocked=1 flight=true/stopping")
	close(fake.Hold)
	tuitest.WaitFrame(t, h, "agents=2 blocked=1 flight=false/")
	assert.Equal(t, []string{"list", "stop ws.rev", "list"}, fake.Calls())
	require.NoError(t, tm.Quit())
}

func TestAStopTheServerRefusesLeavesTheAgent(t *testing.T) {
	fake := &tuitest.FakeAgents{Agents: team, StopErr: errors.New("boom")}
	h := storeHost(fake)
	tm := tuitest.Start(t, h, 100, 5)
	tuitest.WaitFrame(t, h, "agents=3")
	tm.Send(agents.Stop{Label: "ws.rev"})
	tuitest.WaitFrame(t, h, "agents=3 blocked=1 flight=false/")
	require.Eventually(t, func() bool { return len(fake.Calls()) == 2 }, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, tm.Quit())
}

func TestASecondStopIsRefusedWithErrBusy(t *testing.T) {
	fake := &tuitest.FakeAgents{Agents: team, Hold: make(chan struct{})}
	defer close(fake.Hold)
	s := agents.New(agents.Options{Client: fake})
	s, _ = s.Update(agents.Stop{Label: "ws.rev"})
	_, cmd := s.Update(agents.Stop{Label: "ws.rev"})
	require.NotNil(t, cmd)
	f, ok := cmd().(agents.Failed)
	require.True(t, ok)
	assert.ErrorIs(t, f.Err, agents.ErrBusy)
}

func TestAStaleSnapshotIsDroppedAndAFailedRefreshKeepsTheList(t *testing.T) {
	s := agents.New(agents.Options{})
	s, _ = s.Update(agents.Snapshot{ReqID: 5, List: team})
	s, _ = s.Update(agents.Snapshot{ReqID: 4, List: nil})
	s, _ = s.Update(agents.RefreshFailed{ReqID: 6, Err: errors.New("down")})
	assert.Len(t, s.State().List(), 3)
}

func TestResultsReportTheirOutcome(t *testing.T) {
	boom := errors.New("down")
	assert.Equal(t, store.Outcome{Source: "agents", At: now, Refresh: true}, agents.Snapshot{At: now}.Outcome())
	assert.Equal(t, store.Outcome{Source: "agents", At: now, Err: boom, Refresh: true}, agents.RefreshFailed{Err: boom, At: now}.Outcome())
	assert.Equal(t, "Stopped ws.rev", agents.Applied{Action: agents.Stop{Label: "ws.rev"}, At: now}.Outcome().Text)
	f := agents.Failed{Action: agents.Stop{Label: "ws.rev"}, Err: boom, At: now}.Outcome()
	assert.Equal(t, "Could not stop ws.rev", f.Text)
	assert.Equal(t, agents.Stop{Label: "ws.rev"}, f.Retry)
}

func hasMsg[T tea.Msg](msgs []tea.Msg) (T, bool) {
	for _, m := range msgs {
		if v, ok := m.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func collect(msg tea.Msg) []tea.Msg {
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		if c != nil {
			out = append(out, collect(c())...)
		}
	}
	return out
}
