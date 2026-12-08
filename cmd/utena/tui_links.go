package main

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const tuiLinkWindow = 5

type linkKind int

const (
	linkNone linkKind = iota
	linkWeb
	linkDoc
)

var tuiURLPattern = regexp.MustCompile("https?://[^\\s<>\"'`]+")

type tuiOpenMsg struct {
	url string
	err error
}

// tuiLinksIn lists the http(s) URLs in text, in order, without repeats.
func tuiLinksIn(text string) []string {
	var out []string
	for _, u := range tuiURLPattern.FindAllString(text, -1) {
		u = strings.TrimRight(u, ".,;:!?)]}>")
		if _, ok := tuiWebURL(u); ok && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// tuiWebURL accepts only an absolute http or https URL with a host and no
// white space or control character, so it can never read as an option to the opener.
func tuiWebURL(link string) (string, bool) {
	l := strings.ToLower(link)
	if !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		return "", false
	}
	if strings.IndexFunc(link, func(r rune) bool { return tuiUnsafeRune(r) || unicode.IsSpace(r) }) >= 0 {
		return "", false
	}
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return "", false
	}
	return link, true
}

// itemLinks is the gate's link first, then the URLs in the item's notes.
func (m *tuiModel) itemLinks() []string {
	var out []string
	if l := m.item.wait.link; l != "" {
		out = append(out, l)
	}
	for _, u := range tuiLinksIn(tuiSafeLines(m.item.notes)) {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

func (m *tuiModel) linkIndex() int {
	return max(0, min(m.item.link, len(m.itemLinks())-1))
}

func (m *tuiModel) selectedLink() string {
	links := m.itemLinks()
	if len(links) == 0 {
		return ""
	}
	return links[m.linkIndex()]
}

func (m *tuiModel) moveLink(by int) {
	n := len(m.itemLinks())
	if n < 2 {
		return
	}
	m.item.link = (m.linkIndex() + by + n) % n
	m.item.docFail = ""
}

// linkTarget says what enter does with the selected link.
func (m *tuiModel) linkTarget() (kind linkKind, target, reason string) {
	link := m.selectedLink()
	if u, ok := tuiWebURL(link); ok {
		return linkWeb, u, ""
	}
	path, reason := tuiDocPath(link, m.opts.home, m.opts.cwd)
	if reason != "" {
		return linkNone, "", reason
	}
	return linkDoc, path, ""
}

func (m *tuiModel) linkOpenable() bool {
	if m.item.ans.mode == ansGone {
		return false
	}
	kind, _, _ := m.linkTarget()
	return kind != linkNone
}

func (m *tuiModel) openHint() [2]string {
	if kind, _, _ := m.linkTarget(); kind == linkWeb {
		return [2]string{"⏎", "open"}
	}
	return [2]string{"⏎", "read"}
}

// linkHints are the hints for the link keys, when there is something to pick or copy.
func (m *tuiModel) linkHints(hint func(key.Binding) [2]string) [][2]string {
	var out [][2]string
	if len(m.itemLinks()) > 1 {
		out = append(out, hint(m.keys.linkNext))
	}
	if m.selectedLink() != "" {
		out = append(out, hint(m.keys.copy))
	}
	return out
}

func (m *tuiModel) openSelected() tea.Cmd {
	kind, target, reason := m.linkTarget()
	switch {
	case m.selectedLink() == "" || m.item.ans.mode == ansGone:
		return nil
	case kind == linkWeb:
		return m.openWebCmd(target)
	case kind == linkDoc:
		return m.readDocCmd(target, nil, false)
	}
	m.docErr = reason
	return nil
}

func (m *tuiModel) openWebCmd(target string) tea.Cmd {
	if m.src.open == nil {
		m.docErr = "this build cannot open a link"
		return nil
	}
	src, ctx := m.src, m.ctx
	return func() tea.Msg { return tuiOpenMsg{url: target, err: src.open(ctx, target)} }
}

func (m *tuiModel) openReply(msg tuiOpenMsg) {
	if msg.err != nil {
		m.docErr = "could not open " + tuiSafeText(msg.url) + ": " + tuiSafeText(msg.err.Error())
		return
	}
	m.notice = "opened " + tuiSafeText(msg.url)
}

func (m *tuiModel) copySelected() tea.Cmd {
	link := tuiSafeText(m.selectedLink())
	if link == "" {
		return nil
	}
	m.notice = "sent to the clipboard (OSC 52): " + link
	return tea.SetClipboard(link)
}

func (m *tuiModel) linkLines(p palette, w int) []string {
	links := m.itemLinks()
	rows := m.artifactRows(p, w)
	if len(links) == 0 {
		if len(rows) > 0 {
			return rows
		}
		return []string{p.fg(p.muted).Render("None linked.")}
	}
	sel := m.linkIndex()
	start := max(0, min(sel-tuiLinkWindow/2, len(links)-tuiLinkWindow))
	var lines []string
	for i := start; i < min(start+tuiLinkWindow, len(links)); i++ {
		text := tuiSafeText(links[i])
		switch {
		case len(links) == 1:
			lines = append(lines, "▤ "+p.bold().Render(text))
		case i == sel:
			lines = append(lines, "▸ "+p.bold().Render(text))
		default:
			lines = append(lines, "▤ "+text)
		}
	}
	if len(links) > 1 {
		lines = append(lines, p.fg(p.muted).Render(fmt.Sprintf("link %d of %d", sel+1, len(links))))
	}
	note := m.item.docFail
	if note == "" {
		kind, target, reason := m.linkTarget()
		switch {
		case kind == linkWeb:
			note = "⏎ open it in the browser"
		case reason != "":
			note = reason
		case target == m.selectedLink():
			note = "⏎ read it here"
		default:
			note = "⏎ read " + tuiMiddleCut(target, w-len("⏎ read "))
		}
	}
	for _, l := range tuiWrapWords(note, w) {
		lines = append(lines, p.fg(p.muted).Render(ansi.Truncate(l, w, "")))
	}
	return append(lines, rows...)
}
