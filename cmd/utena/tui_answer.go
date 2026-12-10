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

const tuiAnswerWarning = "Approving closes the task and lets the work that waits on it go on. Requesting changes sends it back to its holder."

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
	// ansEditing waits for $VISUAL or $EDITOR to return the text of an approve or send-back.
	ansEditing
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
	// noteOptional lets an empty text through to the confirm: a plain approval has no note.
	noteOptional bool
	text         string
	err          string
	checkGen     int
	after        ansAfter
	line         string
	fromDoc      bool
	closed       *api.WorkItem
}

type tuiEditMsg struct {
	text string
	err  error
}

type tuiAnswerMsg struct {
	id  string
	err error
}

func (a *tuiAnswer) start(choice string, withText bool) {
	a.choice, a.withText, a.text, a.err = choice, withText, "", ""
	a.noteOptional = choice == tuiAnswerApproved || choice == tuiAnswerDone
	a.mode = ansConfirm
	if withText {
		a.mode = ansText
	}
}

// startEditor is a or c: the text of the answer is written in the editor.
func (a *tuiAnswer) startEditor(choice string) {
	a.choice, a.withText, a.text, a.err = choice, false, "", ""
	a.noteOptional = choice == tuiAnswerApproved
	a.mode = ansEditing
}

// answerEditCmd opens the editor on the draft notes when a or c waits for it.
func (m *tuiModel) answerEditCmd() tea.Cmd {
	a := &m.item.ans
	if a.mode != ansEditing {
		return nil
	}
	if m.src.edit == nil {
		a.mode, a.err = ansKeys, "No editor to write the answer in"
		return nil
	}
	return m.src.edit(m.ctx, m.editorName(), m.notesText())
}

func (a *tuiAnswer) add(s string) {
	a.text += tuiCleanText(s)
}

func tuiCleanText(s string) string {
	return tuiSafeLines(s)
}

func tuiAnswerWords(answer string) string {
	switch answer {
	case tuiAnswerChanges:
		return "changes requested"
	case tuiAnswerDone:
		return "marked done"
	case tuiAnswerPause:
		return "paused"
	}
	return answer
}

func tuiShellQuote(s string) string {
	if strings.ContainsAny(s, "\n\t") {
		return "$'" + strings.NewReplacer("\\", "\\\\", "'", "\\'", "\n", "\\n", "\t", "\\t").Replace(s) + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func tuiAnswerCommand(id, answer, text string) string {
	switch answer {
	case tuiAnswerDone:
		cmd := "utena work done " + id
		if text != "" {
			cmd += " --reason " + tuiShellQuote(text)
		}
		return cmd
	case tuiAnswerPause:
		return "utena work pause " + id + " " + tuiShellQuote(text)
	}
	if answer == tuiAnswerApproved {
		cmd := "utena work approve " + id
		if text != "" {
			cmd += " --reason " + tuiShellQuote(text)
		}
		return cmd
	}
	return "utena work send-back " + id + " --reason " + tuiShellQuote(text)
}

func (m *tuiModel) canAnswer() bool {
	return m.answerKeysOn() && m.item.ans.mode == ansKeys
}

func (m *tuiModel) answerKeysOn() bool {
	return m.screen == screenItem && (m.item.wait.kind == kindApproval || m.item.wait.kind == kindAsk || m.item.wait.kind == kindTask)
}

func (m *tuiModel) answerTyping() bool {
	return m.screen == screenItem && m.item.ans.mode == ansText
}

func (m *tuiModel) answerLocked() bool {
	return m.screen == screenItem && slices.Contains([]ansMode{ansConfirm, ansSending, ansChecking, ansEditing}, m.item.ans.mode)
}

func (m *tuiModel) answerStart(k tea.KeyPressMsg) bool {
	if !m.canAnswer() {
		return false
	}
	a := &m.item.ans
	kind := m.item.wait.kind
	switch {
	case key.Matches(k, m.keys.approve) && kind == kindApproval:
		a.startEditor(tuiAnswerApproved)
	case key.Matches(k, m.keys.changes) && kind == kindApproval:
		a.startEditor(tuiAnswerChanges)
	case key.Matches(k, m.keys.done) && kind == kindAsk:
		a.start(tuiAnswerDone, true)
	case key.Matches(k, m.keys.pause):
		a.start(tuiAnswerPause, true)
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
		if a.text == "" && !a.noteOptional {
			a.err = "Write a line first"
			return m, nil
		}
		a.mode = ansConfirm
	case k.String() == "esc":
		a.mode, a.text = ansKeys, ""
	case key.Matches(k, m.keys.editor):
		return m, m.editAnswer()
	case k.String() == "backspace":
		_, n := utf8.DecodeLastRuneInString(a.text)
		a.text = a.text[:len(a.text)-n]
	case k.Text != "":
		a.add(k.Text)
	}
	return m, nil
}

func (m *tuiModel) editAnswer() tea.Cmd {
	a := &m.item.ans
	if m.opts.editor == "" || m.src.edit == nil {
		a.err = "$EDITOR is not set: type the answer here"
		return nil
	}
	return m.src.edit(m.ctx, m.opts.editor, a.text)
}

func (m *tuiModel) editReply(msg tuiEditMsg) {
	a := &m.item.ans
	if m.screen != screenItem || (a.mode != ansText && a.mode != ansEditing) {
		return
	}
	text := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(msg.text, ""), "\r\n", "\n"), "\r", "\n"))
	if a.mode == ansEditing {
		// a and c: what was saved is the answer; the confirm shows the command it runs.
		switch {
		case msg.err != nil:
			a.mode, a.err = ansKeys, "The editor failed: "+tuiSafeText(msg.err.Error())
		case text == "" && !a.noteOptional:
			a.mode, a.err = ansKeys, "The editor left nothing: write why to send it back"
		default:
			a.text, a.mode = tuiCleanText(text), ansConfirm
		}
		return
	}
	switch {
	case msg.err != nil:
		a.err = "The editor failed: " + tuiSafeText(msg.err.Error())
	case text == "":
		a.err = "The editor left nothing: write something first"
	default:
		a.text = tuiCleanText(text)
	}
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
	if msg.err == nil && (a.choice == tuiAnswerApproved || a.choice == tuiAnswerChanges) {
		m.notes = nil
	}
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

func (m *tuiModel) checkVanished(fromDoc bool) tea.Cmd {
	m.item.ans.after = afterVanished
	return m.startCheck(fromDoc)
}

func (m *tuiModel) startCheck(fromDoc bool) tea.Cmd {
	a := &m.item.ans
	a.mode, a.fromDoc, a.err = ansChecking, fromDoc, ""
	cmd := m.showCmd(m.item.wait)
	a.checkGen = m.showGen
	return cmd
}

func (m *tuiModel) answerChecked(msg tuiShowMsg) (bool, tea.Cmd) {
	a := &m.item.ans
	if a.mode != ansChecking || m.screen != screenItem || msg.id != m.item.wait.id || msg.gen < a.checkGen {
		return false, nil
	}
	it := msg.resp.Item
	if msg.err == nil && (it.Status == "closed" || ((a.after == afterSent || a.after == afterFailed) && !it.Done && a.choice == tuiAnswerChanges) ||
		a.after == afterSent && (a.choice == tuiAnswerDone || a.choice == tuiAnswerPause)) {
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
		if msg.err == nil && !it.Done {
			a.mode = ansNoAction
		}
	case afterBad:
		a.mode = ansKeys
		if a.withText {
			a.mode = ansText
		}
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
	if m.from == screenNow && homeBlock(m.item.wait.kind) < 2 {
		m.notice = "that item no longer waits on you"
	}
	m.syncCursors()
}

func (m *tuiModel) answerHints(hint func(key.Binding) [2]string) [][][2]string {
	a := m.item.ans
	back := hint(m.keys.back)
	switch a.mode {
	case ansKeys:
		pairs := m.partKeys()
		if g := m.goalHint(); g != ([2]string{}) {
			pairs = append(pairs, g)
		}
		withRead := slices.Clone(pairs)
		if m.linkOpenable() {
			withRead = append(withRead, m.openHint())
		}
		return [][][2]string{
			append(slices.Concat(withRead, m.linkHints(hint)), [2]string{"↑↓", "scroll"}, back),
			append(slices.Clone(withRead), [2]string{"↑↓", "scroll"}, back),
			append(slices.Clone(withRead), back),
			append(slices.Clone(pairs), back),
		}
	case ansText:
		if m.opts.editor != "" {
			return [][][2]string{{{"⏎", "review the answer"}, hint(m.keys.editor), {"esc", "back"}}, {{"⏎", "review"}, hint(m.keys.editor), {"esc", "back"}}, {{"⏎", "review"}, {"esc", "back"}}}
		}
		return [][][2]string{{{"⏎", "review the answer"}, {"esc", "back"}}, {{"⏎", "review"}, {"esc", "back"}}}
	case ansConfirm:
		return [][][2]string{{{"y", "send the answer"}, {"esc", "back"}}}
	case ansSending, ansChecking, ansEditing:
		return [][][2]string{{hint(m.keys.quit)}}
	case ansDone:
		var first [][2]string
		if m.linkOpenable() {
			first = append(first, m.openHint())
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
	if !m.answerKeysOn() {
		return nil
	}
	if a.mode == ansNoAction {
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
	return nil
}

// partKeys are the keys for my part of the open Item: a and c to approve, d to do, p to pause;
// anything else is read-only.
func (m *tuiModel) partKeys() [][2]string {
	var pairs [][2]string
	switch m.item.wait.kind {
	case kindApproval:
		pairs = append(pairs, [2]string{"a", "approve"}, [2]string{"c", "send back"})
	case kindAsk:
		pairs = append(pairs, [2]string{"d", "done"})
	}
	if m.answerKeysOn() {
		pairs = append(pairs, [2]string{"p", "pause"})
	}
	return pairs
}

// partKeysText is the keys for my part as plain text.
func (m *tuiModel) partKeysText() string {
	var parts []string
	for _, kv := range m.partKeys() {
		parts = append(parts, kv[0]+" "+kv[1])
	}
	return strings.Join(parts, " ")
}

func (m *tuiModel) answerPrompt(p palette, w int) []string {
	a := m.item.ans
	title := "Approve"
	switch a.choice {
	case tuiAnswerChanges:
		title = "Send back"
	case tuiAnswerDone:
		title = "Done"
	case tuiAnswerPause:
		title = "Pause"
	}
	var out []string
	prompt := title + ": write what to change, then ⏎"
	if a.noteOptional {
		prompt = title + ": write a note, or ⏎ to approve with none"
	}
	if m.opts.editor != "" {
		prompt += " (ctrl+e: write it in $EDITOR)"
	}
	for _, l := range tuiWrap(prompt, w-4) {
		out = append(out, "  "+p.fg(p.muted).Render(l))
	}
	avail := w - 5
	text := strings.ReplaceAll(a.text, "\n", "↵")
	if n := ansi.StringWidth(text); n > avail-1 {
		text = ansi.TruncateLeft(text, n-(avail-2), "…")
	}
	return append(out, "  "+p.fg(p.accent).Render(">")+" "+text+p.fg(p.muted).Render("▏"))
}

func tuiField(p palette, name, value string, labelW, wrapW int) []string {
	var out []string
	for i, l := range tuiWrap(value, wrapW) {
		prefix := strings.Repeat(" ", labelW)
		if i == 0 {
			prefix = p.fg(p.muted).Render(tuiFit(name, labelW))
		}
		out = append(out, prefix+l)
	}
	return out
}

func (m *tuiModel) answeredLines(p palette, w int) []string {
	it := m.item.ans.closed
	if c := m.item.ans.choice; c == tuiAnswerDone || c == tuiAnswerPause {
		out := tuiIndent(tuiField(p, "Answered", tuiAnswerWords(c), 11, w-2-11))
		if t := m.item.ans.text; t != "" {
			out = append(out, tuiIndent(tuiField(p, "Text", tuiSafeLines(t), 11, w-2-11))...)
		}
		return out
	}
	field := func(name, value string) []string {
		return tuiIndent(tuiField(p, name, value, 11, w-2-11))
	}
	var out []string
	ans := tuiAnswerOf(*it)
	if ans == nil && it.Status != "closed" && m.item.ans.choice == tuiAnswerChanges {
		// A send-back closes nothing: what was sent is what this view shows.
		ans = &tuiAnswerRecord{Answer: tuiAnswerChanges, Text: m.item.ans.text}
	}
	if ans != nil {
		line := tuiAnswerWords(tuiSafeText(ans.Answer))
		if ans.By != "" {
			line += ", by " + tuiSafeText(ans.By)
		}
		if it.ClosedAt != nil {
			line += ", " + age(m.clock().Sub(*it.ClosedAt))
		}
		out = append(out, field("Answered", line)...)
		if ans.Text != "" {
			out = append(out, field("Text", tuiSafeLines(ans.Text))...)
		}
	} else {
		out = append(out, "  "+p.fg(p.muted).Render("Closed without a recorded answer"))
		if it.CloseReason != "" {
			out = append(out, field("Reason", tuiSafeText(it.CloseReason))...)
		}
	}
	for _, l := range tuiWrap("The answer is recorded on the task.", w-4) {
		out = append(out, "  "+p.fg(p.muted).Render(l))
	}
	return out
}

func (m *tuiModel) confirmBox(p palette, w, budget int) []string {
	a := m.item.ans
	inner := max(w-4, 8)
	field := func(name, value string) []string { return tuiField(p, name, value, 7, inner-7) }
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
		text = field("Text", tuiSafeLines(a.text))
	}
	runs = field("Runs", tuiSafeLines(tuiAnswerCommand(m.item.wait.id, a.choice, a.text)))
	var warn []string
	warning := tuiAnswerWarning
	switch a.choice {
	case tuiAnswerDone:
		warning = "Done sends it to its approver."
	case tuiAnswerPause:
		warning = "A paused task waits until someone resumes it."
	}
	for _, l := range tuiWrap(warning, inner) {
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
