package newagent_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newagent"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	tab   = tea.KeyPressMsg{Code: tea.KeyTab}
	send  = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
)

func feed(msgs ...tea.Msg) (common.Overlay, tea.Cmd) {
	o := newagent.New(tuitest.PlainTheme(), "ut-g1", "127.0.0.1")
	var cmd tea.Cmd
	for _, m := range msgs {
		o, cmd = o.Update(m)
	}
	return o, cmd
}

func typed(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, tuitest.Key(r))
	}
	return out
}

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

func TestTheFormStartsWithTheDefaultsAndSendsThemWithThePrompt(t *testing.T) {
	msgs := []tea.Msg{tab, tab, tab, tab}
	msgs = append(msgs, typed("Do it")...)
	msgs = append(msgs, send)
	_, cmd := feed(msgs...)
	assert.Contains(t, messages(cmd), agents.CreateMsg{Req: agents.Request{Goal: "ut-g1", Host: "127.0.0.1", Workspace: "ut-g1", Kind: "claude", Name: "lead", Prompt: "Do it"}})
}

func TestADefaultCanBeEdited(t *testing.T) {
	msgs := []tea.Msg{tab}
	for range "ut-g1" {
		msgs = append(msgs, tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	msgs = append(msgs, typed("work")...)
	msgs = append(msgs, tab, tab, tab)
	msgs = append(msgs, typed("x")...)
	msgs = append(msgs, send)
	_, cmd := feed(msgs...)
	assert.Contains(t, messages(cmd), agents.CreateMsg{Req: agents.Request{Goal: "ut-g1", Host: "127.0.0.1", Workspace: "work", Kind: "claude", Name: "lead", Prompt: "x"}})
}

func TestAnEmptyHostIsRefusedInPlaceAndSendsNothing(t *testing.T) {
	msgs := []tea.Msg{}
	for range "127.0.0.1" {
		msgs = append(msgs, tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	msgs = append(msgs, enter)
	o, cmd := feed(msgs...)
	assert.Empty(t, messages(cmd))
	assert.Contains(t, ansi.Strip(o.View(tuitest.PlainTheme())), "the host is empty")
}

func TestTheKindIsChosenWithTheArrowsFromClaudeAndOpencode(t *testing.T) {
	msgs := []tea.Msg{tab, tab, tea.KeyPressMsg{Code: tea.KeyRight}, tab, tab}
	msgs = append(msgs, typed("x")...)
	msgs = append(msgs, send)
	_, cmd := feed(msgs...)
	assert.Contains(t, messages(cmd), agents.CreateMsg{Req: agents.Request{Goal: "ut-g1", Host: "127.0.0.1", Workspace: "ut-g1", Kind: "opencode", Name: "lead", Prompt: "x"}})
}

func TestAnEmptyPromptIsRefusedInPlaceAndSendsNothing(t *testing.T) {
	o, cmd := feed(tab, tab, tab, tab, send)
	assert.Empty(t, messages(cmd))
	assert.Contains(t, ansi.Strip(o.View(tuitest.PlainTheme())), "the prompt is empty")
}
