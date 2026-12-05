package main

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
)

const tuiAnswerLimit = 500

const tuiAnswerWarning = "This cannot be undone: any answer lets the work that waits go on, and utena cannot reopen a closed sign-off."

type ansMode int

const (
	ansKeys ansMode = iota
	ansText
	ansConfirm
	ansSending
	ansChecking
	ansDone
	ansGone
	ansNoAction
)

type ansAfter int

const (
	afterVanished ansAfter = iota
	afterSent
	afterConflict
	afterBad
	afterMissing
	afterAuth
	afterFailed
)

type tuiAnswer struct {
	mode     ansMode
	choice   string
	withText bool
	text     string
	err      string
	checkGen int
	after    ansAfter
	line     string
	fromDoc  bool
	closed   *api.WorkItem
}

type tuiAnswerMsg struct {
	id  string
	err error
}

func (a *tuiAnswer) start(choice string, withText bool) {
	a.choice, a.withText, a.text, a.err = choice, withText, "", ""
	a.mode = ansConfirm
	if withText {
		a.mode = ansText
	}
}

func (a *tuiAnswer) add(s string) {
	s = tuiCleanLine(s)
	room := tuiAnswerLimit - utf8.RuneCountInString(a.text)
	if room <= 0 {
		return
	}
	if r := []rune(s); len(r) > room {
		s = string(r[:room])
	}
	a.text += s
}

func tuiCleanLine(s string) string {
	var b strings.Builder
	for _, r := range strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(strings.ToValidUTF8(s, "")) {
		if !tuiUnsafeRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func tuiAnswerWords(answer string) string {
	switch answer {
	case api.AnswerChanges:
		return "changes requested"
	}
	return answer
}

func tuiShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func tuiAnswerCommand(id, answer, text string) string {
	cmd := "utena work close " + id + " --answer " + answer
	if text != "" {
		cmd += " --reason " + tuiShellQuote(text)
	}
	return cmd
}

func (m *tuiModel) canAnswer() bool {
	return m.screen == screenItem && m.item.wait.kind == kindSignOff && m.item.ans.mode == ansKeys
}

func (m *tuiModel) answerKeysOn() bool {
	return m.screen == screenItem && m.item.wait.kind == kindSignOff
}

func (m *tuiModel) answerTyping() bool {
	return m.screen == screenItem && m.item.ans.mode == ansText
}

func (m *tuiModel) answerLocked() bool {
	if m.screen != screenItem {
		return false
	}
	switch m.item.ans.mode {
	case ansConfirm, ansSending, ansChecking:
		return true
	}
	return false
}

func (m *tuiModel) answerStart(k tea.KeyPressMsg) bool {
	if !m.canAnswer() {
		return false
	}
	a := &m.item.ans
	switch {
	case key.Matches(k, m.keys.approve):
		a.start(api.AnswerApproved, false)
	case key.Matches(k, m.keys.note):
		a.start(api.AnswerApproved, true)
	case key.Matches(k, m.keys.changes):
		a.start(api.AnswerChanges, true)
	case key.Matches(k, m.keys.reject):
		a.start(api.AnswerRejected, true)
	default:
		return false
	}
	return true
}

func (m *tuiModel) answerTextKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	a := &m.item.ans
	switch {
	case k.String() == "ctrl+c":
		return m, tea.Quit
	case key.Matches(k, m.keys.confirm):
		a.text = strings.TrimSpace(a.text)
		if a.text == "" {
			a.err = "Write a line first"
			return m, nil
		}
		a.mode = ansConfirm
	case k.String() == "esc":
		a.mode, a.text = ansKeys, ""
	case k.String() == "backspace":
		_, n := utf8.DecodeLastRuneInString(a.text)
		a.text = a.text[:len(a.text)-n]
	case k.Text != "":
		a.add(k.Text)
	}
	return m, nil
}

func (m *tuiModel) answerLockedKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	a := &m.item.ans
	if a.mode != ansConfirm {
		return m, nil
	}
	switch {
	case key.Matches(k, m.keys.yes):
		return m, m.sendAnswer()
	case key.Matches(k, m.keys.back):
		a.mode = ansKeys
		if a.withText {
			a.mode = ansText
		}
	}
	return m, nil
}

func (m *tuiModel) sendAnswer() tea.Cmd {
	a := &m.item.ans
	a.mode, a.err = ansSending, ""
	src, ctx, id, choice, text := m.src, m.ctx, m.item.wait.id, a.choice, a.text
	return func() tea.Msg {
		return tuiAnswerMsg{id: id, err: src.answer(ctx, id, choice, text)}
	}
}

func (m *tuiModel) answerReply(msg tuiAnswerMsg) tea.Cmd {
	a := &m.item.ans
	if m.screen != screenItem || msg.id != m.item.wait.id || a.mode != ansSending {
		return nil
	}
	a.after, a.line = afterSent, ""
	if msg.err != nil {
		var apiErr *api.Error
		text := tuiSafeText(msg.err.Error())
		a.after, a.line = afterFailed, "Not sent or not finished: "+text
		if errors.As(msg.err, &apiErr) {
			switch apiErr.Status {
			case 409:
				a.after, a.line = afterConflict, "Not sent: "+text
			case 400:
				a.after, a.line = afterBad, text
			case 404:
				a.after, a.line = afterMissing, "Not sent: it no longer exists"
			case 401:
				a.after, a.line = afterAuth, text
			}
		}
	}
	return m.startCheck(false)
}

func (m *tuiModel) startCheck(fromDoc bool) tea.Cmd {
	a := &m.item.ans
	a.mode, a.fromDoc, a.err = ansChecking, fromDoc, ""
	cmd := m.showCmd(m.item.wait.id)
	a.checkGen = m.showGen
	return cmd
}

func (m *tuiModel) answerChecked(msg tuiShowMsg) (bool, tea.Cmd) {
	a := &m.item.ans
	if a.mode != ansChecking || m.screen != screenItem || msg.id != m.item.wait.id || msg.gen < a.checkGen {
		return false, nil
	}
	it := msg.resp.Item
	if msg.err == nil && it.Status == "closed" && (it.Answer != nil || !a.fromDoc) {
		a.closed, a.mode, a.err = &it, ansDone, ""
		if a.after == afterConflict {
			a.err = a.line
		}
		return true, m.fetchList()
	}
	if a.after == afterVanished {
		if a.fromDoc {
			m.leaveToList()
			return true, nil
		}
		a.mode = ansGone
		return true, nil
	}
	a.err = a.line
	switch a.after {
	case afterSent:
		a.err = "Not sent or not finished: the question still reads as open"
		if msg.err != nil {
			a.err = "Not sent or not finished: could not read the question: " + tuiSafeText(msg.err.Error())
		}
		a.mode = ansConfirm
	case afterConflict:
		a.mode = ansConfirm
		if msg.err == nil && !slices.Contains(it.Tags, api.SignOffTag) {
			a.mode = ansNoAction
		}
	case afterBad:
		a.mode = ansText
	case afterMissing:
		a.mode = ansGone
	default:
		a.mode = ansConfirm
	}
	return true, nil
}

func (m *tuiModel) leaveToList() {
	m.screen = m.from
	m.notice = "that item is no longer listed"
	if m.from == screenNow {
		m.notice = "that item no longer waits on you"
	}
	m.syncCursors()
}

func (m *tuiModel) answerHints(hint func(key.Binding) [2]string) [][][2]string {
	a := m.item.ans
	back := hint(m.keys.back)
	switch a.mode {
	case ansKeys:
		pairs := [][2]string{{"a", "approve"}, {"o", "with a note"}, {"c", "changes"}, {"x", "reject"}}
		withRead := slices.Clone(pairs)
		if m.docOpenable() {
			withRead = append(withRead, hint(m.keys.read))
		}
		return [][][2]string{
			append(slices.Clone(withRead), [2]string{"↑↓", "next"}, back),
			append(slices.Clone(withRead), back),
			append(slices.Clone(pairs), back),
		}
	case ansText:
		return [][][2]string{{{"⏎", "review the answer"}, {"esc", "back"}}, {{"⏎", "review"}, {"esc", "back"}}}
	case ansConfirm:
		return [][][2]string{{{"y", "send the answer"}, {"esc", "back"}}}
	case ansSending, ansChecking:
		return [][][2]string{{hint(m.keys.quit)}}
	case ansDone:
		var first [][2]string
		if m.docOpenable() {
			first = append(first, hint(m.keys.read))
		}
		return [][][2]string{append(first, back, hint(m.keys.refresh)), {back}}
	case ansGone:
		return [][][2]string{{back}}
	}
	return nil
}

func (m *tuiModel) answerArea(p palette, w, budget int) []string {
	a := &m.item.ans
	muted := func(s string) string { return p.fg(p.muted).Render(s) }
	rule := tuiRuled(p, "YOUR ANSWER", w)
	if m.item.wait.kind != kindSignOff || a.mode == ansNoAction {
		return []string{rule, muted("  No answer action for this one in v1")}
	}
	switch a.mode {
	case ansText:
		return append([]string{rule}, m.answerPrompt(p, w)...)
	case ansConfirm, ansSending, ansChecking:
		return m.confirmBox(p, w, budget)
	case ansDone:
		return append([]string{rule}, m.answeredLines(p, w)...)
	case ansGone:
		return []string{rule, muted("  This no longer waits on you."), muted("  esc goes back to the list.")}
	}
	keyed := func(k, label string) string { return p.fg(p.accent).Render(k) + " " + label }
	if w >= tuiWideWidth {
		return []string{rule, "  " + strings.Join([]string{keyed("a", "approve"), keyed("o", "approve with a note"), keyed("c", "request changes"), keyed("x", "reject")}, "    ")}
	}
	return []string{
		rule,
		"  " + keyed("a", "approve") + "   " + keyed("o", "with a note"),
		"  " + keyed("c", "request changes") + "   " + keyed("x", "reject"),
	}
}

func (m *tuiModel) answerPrompt(p palette, w int) []string {
	a := m.item.ans
	title := map[string]string{api.AnswerChanges: "Request changes", api.AnswerRejected: "Reject"}[a.choice]
	if title == "" {
		title = "Approve with a note"
	}
	var out []string
	for _, l := range tuiWrap(title+": write one line (up to 500 characters), then ⏎", w-4) {
		out = append(out, "  "+p.fg(p.muted).Render(l))
	}
	avail := w - 5
	text := a.text
	if n := ansi.StringWidth(text); n > avail-1 {
		text = ansi.TruncateLeft(text, n-(avail-2), "…")
	}
	return append(out, "  "+p.fg(p.accent).Render(">")+" "+text+p.fg(p.muted).Render("▏"))
}

func (m *tuiModel) answeredLines(p palette, w int) []string {
	it := m.item.ans.closed
	label := func(s string) string { return p.fg(p.muted).Render(tuiFit(s, 11)) }
	field := func(name, value string) []string {
		var out []string
		for i, l := range tuiWrap(value, w-2-11) {
			prefix := strings.Repeat(" ", 11)
			if i == 0 {
				prefix = label(name)
			}
			out = append(out, "  "+prefix+l)
		}
		return out
	}
	var out []string
	if it.Answer != nil {
		line := tuiAnswerWords(tuiSafeText(it.Answer.Answer)) + ", by " + tuiSafeText(it.Answer.By)
		if it.ClosedAt != nil {
			line += ", " + age(m.clock().Sub(*it.ClosedAt))
		}
		out = append(out, field("Answered", line)...)
		if it.Answer.Text != "" {
			out = append(out, field("Text", tuiSafeText(it.Answer.Text))...)
		}
	} else {
		out = append(out, "  "+p.fg(p.muted).Render("Closed without an answer"))
		if it.CloseReason != "" {
			out = append(out, field("Reason", tuiSafeText(it.CloseReason))...)
		}
	}
	for _, l := range tuiWrap("The question is closed and the work that waited on it can go on.", w-4) {
		out = append(out, "  "+p.fg(p.muted).Render(l))
	}
	return out
}

func (m *tuiModel) confirmBox(p palette, w, budget int) []string {
	a := m.item.ans
	inner := max(w-4, 8)
	label := func(s string) string { return p.fg(p.muted).Render(tuiFit(s, 7)) }
	field := func(name, value string) []string {
		var out []string
		for i, l := range tuiWrap(value, inner-7) {
			prefix := strings.Repeat(" ", 7)
			if i == 0 {
				prefix = label(name)
			}
			out = append(out, prefix+l)
		}
		return out
	}
	cut := func(lines []string) []string {
		if len(lines) <= 1 {
			return lines
		}
		first := lines[0]
		return []string{ansi.Truncate(first, inner-1, "") + "…"}
	}
	var head, text, runs []string
	if m.h >= 24 {
		head = append(field("Task", tuiSafeText(m.item.wait.title))[:1], field("Answer", tuiAnswerWords(a.choice))...)
	}
	if a.text != "" {
		text = field("Text", tuiSafeText(a.text))
	}
	runs = field("Runs", tuiSafeText(tuiAnswerCommand(m.item.wait.id, a.choice, a.text)))
	var warn []string
	for _, l := range tuiWrap(tuiAnswerWarning, inner) {
		warn = append(warn, p.fg(p.wait).Render(l))
	}
	last := p.fg(p.accent).Render("y") + " send   " + p.fg(p.accent).Render("esc") + " back"
	switch a.mode {
	case ansSending:
		last = p.fg(p.muted).Render("Sending the answer…")
	case ansChecking:
		last = p.fg(p.muted).Render("Reading what was recorded…")
	}
	total := func() int { return len(head) + len(text) + len(runs) + len(warn) + 1 + 2 }
	for total() > budget {
		switch {
		case len(text) > 1:
			text = cut(text)
		case len(runs) > 1:
			runs = cut(runs)
		case len(text) > 0:
			text = nil
		case len(runs) > 0:
			runs = nil
		default:
			budget = total()
		}
	}
	rows := slices.Concat(head, text, runs, warn, []string{last})
	return tuiBox(p, "Send this answer?", "", rows, w, len(rows)+2, p.accent)
}
