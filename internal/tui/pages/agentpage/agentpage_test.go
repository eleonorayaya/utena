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

func TestAt46ColumnsTheQuestionAndAnswersWrapWithAHangingIndent(t *testing.T) {
	a := blocked
	a.Question = "permission Allow git push to github.com for this whole workspace?"
	p := agentpage.New("ws-a", "impl", store(a, dialog), tuitest.PlainTheme())
	_, _ = p.Update(tea.WindowSizeMsg{Width: 46, Height: 30})
	for _, l := range lines(p) {
		assert.LessOrEqual(t, ansi.StringWidth(l), 46, l)
	}
	got := view(p)
	assert.Contains(t, got, "!  permission Allow git push to github.com for\n   this whole workspace?\n")
	assert.Contains(t, got, "   2  Yes, and don't ask again for this\n      workspace\n")
	assert.Contains(t, got, "   3  No, and tell Claude what to do\n      differently (esc)\n")
}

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
	assert.Equal(t, agents.AnswerMsg{Agent: blocked, Text: "use the bot\n"}, cmd(), "a message is submitted with a newline")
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
	_, _ = p.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.True(t, p.Focused(), "the first esc leaves insert mode")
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
	assert.False(t, p.Focused(), "m opens no message form on an agent that is not blocked")
	assert.NotContains(t, helpOf(p), "message")
	assert.NotContains(t, view(p), "m  Message")
}

func TestAnAgentThatIsNotBlockedShowsItsWholeScreen(t *testing.T) {
	working := blocked
	working.State, working.Question = "working", ""
	p := page(store(working, "❯ 1. fix the row\n  2. add a test\n\nEditing pane.go\n"))
	assert.Contains(t, view(p), "1. fix the row")
	assert.Contains(t, view(p), "Editing pane.go", "a numbered prompt is not taken for a dialog")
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
	yes := []agentpage.Option{{"1", "Yes"}, {"2", "No"}}
	for name, tc := range map[string]struct {
		screen string
		want   []agentpage.Option
		above  string
	}{
		"claude dialog":                    {dialog, []agentpage.Option{{"1", "Yes"}, {"2", "Yes, and don't ask again for this workspace"}, {"3", "No, and tell Claude what to do differently (esc)"}}, "$ git push origin goal-status\nTo github.com:eleonorayaya/utena.git\n\n Allow git push to github.com?\n"},
		"descriptions between the options": {"Which database?\n ❯ 1. Postgres\n     The default for servers\n   2. SQLite\n     One file\n   3. Other\n", []agentpage.Option{{"1", "Postgres"}, {"2", "SQLite"}, {"3", "Other"}}, "Which database?"},
		"box prefix and suffix":            {"╭──╮\n│ Allow?       │\n│ ❯ 1. Yes     │\n│   2. No      │\n╰──╯\n", yes, "╭──╮\n│ Allow?       │"},
		"non-breaking space":               {"❯ 1.\xc2\xa0Yes\n  2.\xc2\xa0No\n", yes, ""},
		"ansi":                             {"\x1b[1mAllow?\x1b[m\n\x1b[36m❯ 1. Yes\x1b[m\n  \x1b[2m2. No\x1b[m\n", yes, "Allow?"},
		"parens and angle marker":          {"Pick\n> 1) Yes\n  2) No\n", yes, "Pick"},
		"only four":                        {"❯ 1. a\n  2. b\n  3. c\n  4. d\n  5. e\n", []agentpage.Option{{"1", "a"}, {"2", "b"}, {"3", "c"}, {"4", "d"}}, ""},
		"a later numbered line does not replace the dialog": {"Allow?\n❯ 1. Yes\n  2. No\nnote: see step\n1. later\n", yes, "Allow?"},
		"a later plain list does not replace the dialog":    {"❯ 1. Yes\n  2. No\n\nPlan:\n1. build\n2. test\n3. ship\n", yes, ""},
		"plan text without a marker":                        {"Plan:\n1. build\n2. test\n3. ship\n", nil, "Plan:\n1. build\n2. test\n3. ship\n"},
		"a gap in the numbers":                              {"❯ 1. a\n  3. c\n", nil, "❯ 1. a\n  3. c\n"},
		"one answer is no dialog":                           {"❯ 1. Continue\n", nil, "❯ 1. Continue\n"},
		"the last marked list":                              {"❯ 1. old\n  2. old\nwork\n❯ 1. new\n  2. newer\n", []agentpage.Option{{"1", "new"}, {"2", "newer"}}, "❯ 1. old\n  2. old\nwork"},
		"none":                                              {"Allow? (y/n)\n2. not a list\n", nil, "Allow? (y/n)\n2. not a list\n"},
		"empty":                                             {"", nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, above := agentpage.Options(tc.screen)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.above, above)
		})
	}
}
