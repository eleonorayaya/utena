package agentpage_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/pages/agentpage"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

const dialog = `$ git push origin goal-status
To github.com:eleonorayaya/utena.git

 Allow git push to github.com?

 ❯ 1. Yes
   2. Yes, and don't ask again for this workspace
   3. No, and tell Claude what to do differently (esc)
`

var blocked = agents.Agent{Server: "h", Workspace: "ws-a", Name: "impl", Kind: "claude", State: "blocked", Question: "permission Allow git push?"}

func store(a agents.Agent, screen string) *agents.Store {
	s, _ := agents.New(nil).Update(agents.Listed{Agents: []agents.Agent{a}})
	if screen != "" {
		s, _ = s.Update(agents.ScreenRead{Agent: a, Screen: agents.Screen{Text: screen, Read: true}})
	}
	return &s
}

func page(s *agents.Store) *agentpage.Page {
	p := agentpage.New("ws-a", "impl", s, tuitest.PlainTheme())
	_, _ = p.Update(tea.WindowSizeMsg{Width: 70, Height: 20})
	return p
}

func press(p *agentpage.Page, s string) tea.Cmd {
	k := tea.KeyPressMsg{Code: rune(s[0]), Text: s}
	if s == "esc" {
		k = tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	_, cmd := p.Update(k)
	return cmd
}

func view(p *agentpage.Page) string { return ansi.Strip(p.View()) }

func lines(p *agentpage.Page) []string { return strings.Split(view(p), "\n") }

func TestInitAsksForTheScreenOfTheAgent(t *testing.T) {
	cmd := page(store(blocked, "")).Init()
	require.NotNil(t, cmd)
	assert.Equal(t, agents.ReadMsg{Agent: blocked}, cmd())

	assert.Nil(t, page(&agents.Store{}).Init(), "an agent the store does not know is not read")
}

func TestABlockedAgentShowsItsLastOutputThenTheQuestionThenTheNumberedAnswers(t *testing.T) {
	p := page(store(blocked, dialog))
	got := view(p)
	assert.Equal(t, "ws-a.impl", strings.Fields(lines(p)[0])[0])
	assert.Contains(t, lines(p)[0], "! blocked")
	order := []string{"$ git push origin goal-status", "!  permission Allow git push?", "1  Yes", "2  Yes, and don't ask again", "3  No, and tell Claude", "m  Message"}
	last := -1
	for _, s := range order {
		i := strings.Index(got, s)
		require.GreaterOrEqual(t, i, 0, s)
		assert.Greater(t, i, last, s)
		last = i
	}
	assert.NotContains(t, got, "4  ")
	assert.NotContains(t, got, "❯", "the dialog's own list is replaced by the numbered answers")
	assert.LessOrEqual(t, len(lines(p)), 20)
}

func TestTheLastOutputKeepsTheLinesThatFit(t *testing.T) {
	var out []string
	for i := range 40 {
		out = append(out, "line "+string(rune('a'+i%26))+strings.Repeat("x", i))
	}
	p := page(store(blocked, strings.Join(out, "\n")+"\n"+dialog))
	assert.LessOrEqual(t, len(lines(p)), 20)
	assert.Contains(t, view(p), "git push origin")
	assert.NotContains(t, view(p), "linea")
}

func TestANumberSendsThatAnswerAndOnlyListedNumbersCount(t *testing.T) {
	s := store(blocked, dialog)
	p := page(s)
	cmd := press(p, "2")
	require.NotNil(t, cmd)
	assert.Equal(t, agents.AnswerMsg{Agent: blocked, Text: "2"}, cmd())
	assert.Nil(t, press(p, "4"), "the dialog has three answers")
	assert.Nil(t, press(p, "9"))
}

func TestWithoutNumberedAnswersOnlyMIsOffered(t *testing.T) {
	p := page(store(blocked, "Press enter to continue\n"))
	assert.Nil(t, press(p, "1"))
	assert.Contains(t, view(p), "m  Message")
	assert.NotContains(t, view(p), "1  ")
	assert.NotContains(t, helpOf(p), "1-4")
	assert.Contains(t, helpOf(p), "message")
}

func helpOf(p *agentpage.Page) string {
	var out []string
	for _, b := range p.Keys().ShortHelp() {
		out = append(out, b.Help().Key+" "+b.Help().Desc)
	}
	return strings.Join(out, " | ")
}

func TestMOpensAFreeMessageThatEnterSends(t *testing.T) {
	p := page(store(blocked, dialog))
	assert.Nil(t, press(p, "m"))
	assert.True(t, p.Focused())
	for _, r := range "use the bot" {
		press(p, string(r))
	}
	assert.Contains(t, view(p), "use the bot")
	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	var got tea.Msg
	for msg := cmd(); msg != nil; {
		if batch, ok := msg.(tea.BatchMsg); ok {
			msg = batch[0]()
			continue
		}
		got = msg
		break
	}
	_, cmd = p.Update(got)
	require.NotNil(t, cmd)
	assert.Equal(t, agents.AnswerMsg{Agent: blocked, Text: "use the bot"}, cmd())
	assert.False(t, p.Focused())
}

func TestAnEmptyMessageIsNotSentAndEscCancelsTheForm(t *testing.T) {
	p := page(store(blocked, dialog))
	press(p, "m")
	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.True(t, p.Focused())
	if cmd != nil {
		_, isAnswer := cmd().(agents.AnswerMsg)
		assert.False(t, isAnswer)
	}
	_, cmd = p.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.NotNil(t, cmd)
	_, _ = p.Update(cmd())
	assert.False(t, p.Focused())
}

func TestWhileTheAnswerIsInFlightTheAnswersAreGone(t *testing.T) {
	s := store(blocked, dialog)
	*s, _ = agents.New(tuitest.NewFakeAgents(blocked)).Send(blocked, "1")
	*s, _ = s.Update(agents.Listed{Agents: []agents.Agent{blocked}})
	*s, _ = s.Update(agents.ScreenRead{Agent: blocked, Screen: agents.Screen{Text: dialog, Read: true}})
	require.True(t, s.Sending(blocked))
	p := page(s)
	assert.Contains(t, view(p), "Sending")
	assert.NotContains(t, view(p), "1  Yes")
	assert.Nil(t, press(p, "1"))
	assert.Nil(t, press(p, "m"))
	assert.NotContains(t, helpOf(p), "message")
}

func TestAnAgentThatIsNoLongerBlockedOffersNoAnswers(t *testing.T) {
	working := blocked
	working.State, working.Question = "working", ""
	p := page(store(working, dialog))
	assert.Contains(t, lines(p)[0], "working")
	assert.NotContains(t, view(p), "1  Yes")
	assert.Nil(t, press(p, "1"))
	assert.Nil(t, press(p, "m"))
}

func TestScreenStatesAreShown(t *testing.T) {
	assert.Contains(t, page(store(blocked, "")).View(), "Reading the screen")

	s := store(blocked, "")
	*s, _ = s.Update(agents.ScreenRead{Agent: blocked, Screen: agents.Screen{Err: assert.AnError, Read: true}})
	assert.Contains(t, page(s).View(), "Could not read the screen")

	assert.Contains(t, page(&agents.Store{}).View(), "not running")
}

func TestBackPops(t *testing.T) {
	cmd := press(page(store(blocked, dialog)), "esc")
	require.NotNil(t, cmd)
	assert.IsType(t, common.PopMsg{}, cmd())
}

func TestRouteIsTheWorkspaceAndTheName(t *testing.T) {
	assert.Equal(t, "ws-a.impl", agentpage.Route(blocked))
	p := agentpage.FromRoute("ws-a.impl", store(blocked, dialog), tuitest.PlainTheme())
	assert.Equal(t, "ws-a.impl", p.Title())
}

func TestOptions(t *testing.T) {
	for name, tc := range map[string]struct {
		screen string
		want   []agentpage.Option
		above  string
	}{
		"claude dialog": {dialog, []agentpage.Option{{"1", "Yes"}, {"2", "Yes, and don't ask again for this workspace"}, {"3", "No, and tell Claude what to do differently (esc)"}}, "$ git push origin goal-status\nTo github.com:eleonorayaya/utena.git\n\n Allow git push to github.com?\n"},
		"parens":        {"Pick\n1) a\n2) b\n", []agentpage.Option{{"1", "a"}, {"2", "b"}}, "Pick"},
		"only four":     {"1. a\n2. b\n3. c\n4. d\n5. e\n", []agentpage.Option{{"1", "a"}, {"2", "b"}, {"3", "c"}, {"4", "d"}}, ""},
		"gap stops":     {"1. a\n3. c\n", []agentpage.Option{{"1", "a"}}, ""},
		"last list":     {"1. old\n2. old\nwork\n1. new\n2. newer\n", []agentpage.Option{{"1", "new"}, {"2", "newer"}}, "1. old\n2. old\nwork"},
		"none":          {"Allow? (y/n)\n2. not a list\n", nil, "Allow? (y/n)\n2. not a list\n"},
		"empty":         {"", nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, above := agentpage.Options(tc.screen)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.above, above)
		})
	}
}
