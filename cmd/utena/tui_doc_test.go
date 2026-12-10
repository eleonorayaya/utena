package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

const tuiDocLink = "/work/docs/login-plan.md"

func docFake(doc string) *tuiFake {
	return &tuiFake{list: tuiFixture(), docs: map[string][]byte{tuiDocLink: []byte(doc)}}
}

func openViewer(t *testing.T, f *tuiFake, opts tuiOptions, w, h int) *tuiModel {
	t.Helper()
	m := newTestModel(f, opts, w, h)
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	settle(m, press(m, "enter"))
	require.Equal(t, screenDoc, m.screen, plain(m))
	return m
}

func longDoc(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n\n", i)
	}
	return b.String()
}

func tick(m *tuiModel) {
	_, cmd := m.Update(tuiTickMsg{gen: m.tickGen})
	settle(m, cmd)
}

func TestTUIDoc_ViewerMatchesTheGoldens(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, w, h)
		view := plain(m)
		checkShape(t, view, w, h)
		golden(t, fmt.Sprintf("tui_doc_%dx%d", w, h), view)
	}
}

func TestTUIDoc_TheItemSaysWhatWillHappenForEveryLinkState(t *testing.T) {
	t.Parallel()

	const own = "/work/docs/login-plan.md"
	states := []struct {
		name, link string
		err        error
		tried      bool
	}{
		{"a path that is its own text", own, nil, false},
		{"a relative path", "docs/login-plan.md", nil, false},
		{"a home path", "~/notes/plan.md", nil, false},
		{"not a path", "https://example.invalid/plan.md", nil, false},
		{"not a .md file", "/work/docs/login-plan.txt", nil, false},
		{"missing", "docs/missing.md", errDocNotFound, true},
		{"not readable", own, errDocDenied, true},
		{"not a regular file", own, errDocNotRegular, true},
		{"a link to a file that is not .md", own, errDocNotMD, true},
		{"over the cap", own, tuiDocTooLarge{size: 2000000}, true},
	}
	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		var all strings.Builder
		for _, st := range states {
			f := &tuiFake{list: tuiFixture(), docs: map[string][]byte{}, docErrs: map[string]error{}}
			taskLink(&f.list, st.link)
			if path, _ := tuiDocPath(st.link, "/home/user", "/work"); path != "" && st.err != nil {
				f.docErrs[path] = st.err
			}
			m := newTestModel(f, tuiOptions{}, w, h)
			settle(m, press(m, "enter"))
			if st.tried {
				settle(m, press(m, "enter"))
			}
			view := plain(m)
			checkShape(t, view, w, h)
			fmt.Fprintf(&all, "=== %s\n%s\n", st.name, view)
		}
		golden(t, fmt.Sprintf("tui_doc_item_%dx%d", w, h), all.String())
	}
}

func TestTUIDoc_ARelativeLinkShowsTheFileItWillReadBeforeAndAfter(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	m := newTestModel(f, tuiOptions{cwd: "/work"}, 120, 35)
	settle(m, press(m, "enter"))
	viewHas(t, plain(m), "▤ login-plan.md", "⏎ read /work/docs/login-plan.md")
	assert.Empty(t, f.reads)
	settle(m, press(m, "enter"))
	assert.Equal(t, []string{tuiDocLink}, f.reads)
	viewHas(t, plain(m), "› login-plan.md")
	assert.NotContains(t, plain(m), tuiDocLink)
}

func TestTUIDoc_ANarrowScreenCutsTheDirectoriesNotTheFileName(t *testing.T) {
	t.Parallel()

	const start = "/work/a/very/long/start/directory/for/a/narrow/screen"
	f := &tuiFake{list: tuiFixture(), docs: map[string][]byte{start + "/docs/login-plan.md": []byte(tuiDocSample)}}
	m := newTestModel(f, tuiOptions{cwd: start}, 60, 14)
	settle(m, press(m, "enter"))
	viewHas(t, plain(m), "⏎ read /work/a/very/long…arrow/screen/docs/login-plan.md")
	settle(m, press(m, "enter"))
	view := plain(m)
	viewHas(t, view, "› login-plan.md")
	assert.NotContains(t, view, "/work/a/very")
}

func TestTUIDoc_ALinkThatIsNotAReadableMarkdownPathNeverCallsReadDoc(t *testing.T) {
	t.Parallel()

	for link, reason := range map[string]string{
		"ftp://example.invalid/plan.md": "Shown as given: not a local file path.",
		"/work/docs/login-plan.txt":     "Shown as given: not a .md file.",
		"plan.md#rules":                 "Shown as given: not a .md file.",
		"file://host/plan.md":           "Shown as given: not a local file path.",
	} {
		f := &tuiFake{list: tuiFixture()}
		taskLink(&f.list, link)
		m := newTestModel(f, tuiOptions{}, 120, 35)
		settle(m, press(m, "enter"))
		viewHas(t, plain(m), reason)
		assert.NotContains(t, plain(m), "⏎ read")
		settle(m, press(m, "enter"))
		assert.Empty(t, f.reads, link)
		assert.Equal(t, screenItem, m.screen)
		viewHas(t, plain(m), reason)
		assert.Equal(t, reason, m.docErr)
		press(m, "down")
		assert.Empty(t, m.docErr)
	}
}

func TestTUIDoc_EnterOnAnItemWithNoLinkSaysNothingAndReadsNothing(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	taskLink(&f.list, "")
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	settle(m, press(m, "enter"))
	assert.Empty(t, f.reads)
	assert.Empty(t, m.docErr)
	assert.Equal(t, screenItem, m.screen)
}

func TestTUIDoc_RenderingNeverReadsAndOneEnterReadsOnce(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	for range 5 {
		m.View()
		m.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
	}
	assert.Empty(t, f.reads)
	settle(m, press(m, "enter"))
	assert.Equal(t, []string{tuiDocLink}, f.reads)
	for range 5 {
		m.View()
	}
	assert.Len(t, f.reads, 1)
	settle(m, press(m, "r"))
	assert.Len(t, f.reads, 2)
}

func TestTUIDoc_AFailedReadSaysWhyOnceAndTheItemStays(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want string
	}{
		{"missing", errDocNotFound, "Shown as given: file not found: " + tuiDocLink},
		{"not readable", errDocDenied, "Shown as given: cannot read it (permission denied)."},
		{"not a regular file", errDocNotRegular, "Shown as given: not a regular file."},
		{"a link to a file that is not .md", errDocNotMD, "Shown as given: the link points to a file that is not .md."},
		{"too large", tuiDocTooLarge{size: 2000000}, "Shown as given: too large to open (2000000 bytes, limit 1 MiB)."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := &tuiFake{list: tuiFixture(), docErrs: map[string]error{tuiDocLink: tt.err}}
			m := newTestModel(f, tuiOptions{}, 120, 35)
			settle(m, press(m, "enter"))
			settle(m, press(m, "enter"))
			assert.Equal(t, screenItem, m.screen)
			assert.Equal(t, tt.want, m.docErr)
			assert.Equal(t, tt.want, m.item.docFail)
			viewHas(t, plain(m), tt.want)
			press(m, "down")
			press(m, "up")
			assert.Empty(t, m.docErr)
			f.docErrs = nil
			f.docs = map[string][]byte{tuiDocLink: []byte("# fine\n")}
			settle(m, press(m, "enter"))
			assert.Equal(t, screenDoc, m.screen)
		})
	}
}

func TestTUIDoc_RForgetsTheLastResultOnTheItem(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), docErrs: map[string]error{tuiDocLink: errDocNotFound}}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	settle(m, press(m, "enter"))
	require.NotEmpty(t, m.item.docFail)
	settle(m, press(m, "r"))
	assert.Empty(t, m.item.docFail)
	viewHas(t, plain(m), "⏎ read /work/docs/login-plan.md")
}

func TestTUIDoc_TheCapOpensAtTheLimitAndRefusesOneOver(t *testing.T) {
	t.Parallel()

	f := docFake(string(bytes.Repeat([]byte("\n"), tuiDocLimit)))
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	settle(m, press(m, "enter"))
	assert.Equal(t, screenDoc, m.screen)

	f = docFake(string(bytes.Repeat([]byte("\n"), tuiDocLimit+1)))
	m = newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	settle(m, press(m, "enter"))
	assert.Equal(t, screenItem, m.screen)
	viewHas(t, plain(m), "Shown as given: too large to open (1048577 bytes, limit 1 MiB).")
}

func TestTUIDoc_NothingFromTheFileReachesTheScreenButText(t *testing.T) {
	t.Parallel()

	hostile := "# Title\r\n\r\nsafe \x1b]8;;http://hidden.invalid\x1b\\link\x1b]8;;\x1b\\ text \x1b[2J done\x07 \x7f \xc2\x9b31m bidi \xe2\x80\xaeoverride\xe2\x80\xac \xe2\x80\x8e \xd8\x9c\n\n" +
		"[a link](https://example.invalid/a)\n\n![the alt](https://example.invalid/i.png)\n\n" +
		"| t [link](https://example.invalid/t) | b |\n|---|---|\n| 1 | 2 |\n\nbad \xff\xfe bytes\n\n\ttabbed\tcell\n\n" +
		"para &#27;[2J &#x1b;]0;title&#7; &#x7f; &#x202e; &#x2066; &#x200e; &#x61c; end\n\n" +
		"z &#27;]0;unterminated\n\nafter-marker\n\n" +
		"| cell &#27;[2J &#x1b;]0;title&#7; &#x7f; | b |\n|---|---|\n| 1 | 2 |\n\n" +
		"[link &#27;[2J &#x1b;]0;title&#7; &#x7f; text](https://example.invalid/n)\n"
	m := openViewer(t, docFake(hostile), tuiOptions{}, 120, 35)
	joined := strings.Join(m.doc.lines, "\n")
	screen := m.View().Content
	for _, text := range []string{joined, screen} {
		assert.NotContains(t, text, "\x1b]8", "an OSC 8 sequence")
		assert.NotContains(t, text, "\x1b[2J")
		assert.NotContains(t, text, "\x07")
		assert.NotContains(t, text, "\x7f")
		assert.NotContains(t, text, "\r")
		for _, r := range []string{"\xe2\x80\xae", "\xe2\x80\xac", "\xe2\x80\x8e", "\xd8\x9c", "\xc2\x9b", "\xe2\x81\xa6"} {
			assert.NotContains(t, text, r)
		}
	}
	assert.Contains(t, joined, "after-marker")
	for _, text := range []string{joined, screen} {
		for i := 0; i < len(text); i++ {
			c := text[i]
			if c < 0x20 && c != '\t' && c != '\n' && c != 0x1b || c == 0x7f {
				t.Errorf("control byte %#x on the screen or in the lines", c)
			}
		}
		assert.Equal(t, text, ansi.Strip(text)[:0]+reSGR(text), "an escape sequence other than SGR")
	}
	stripped := ansi.Strip(joined)
	viewHas(t, stripped, "safe link text", "done", "https://example.invalid/a", "https://example.invalid/t", "the alt", "bad ", "\xef\xbf\xbd")
	assert.NotContains(t, stripped, "\t")
}

func TestTUIDoc_ScrollPageHomeAndEndClamp(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(60)), tuiOptions{}, 80, 24)
	h := m.docHeight()
	total := len(m.doc.lines)
	require.Greater(t, total, 2*h)
	press(m, "up")
	assert.Equal(t, 0, m.doc.y)
	press(m, "down")
	press(m, "j")
	assert.Equal(t, 2, m.doc.c, "j moves the cursor, not the view")
	assert.Equal(t, 0, m.doc.y)
	press(m, "k")
	assert.Equal(t, 1, m.doc.c)
	press(m, "space")
	assert.Equal(t, h, m.doc.y)
	press(m, "b")
	assert.Equal(t, 0, m.doc.y)
	press(m, "pgdown")
	press(m, "pgup")
	assert.Equal(t, 0, m.doc.y)
	press(m, "end")
	assert.Equal(t, total-h, m.doc.y)
	press(m, "down")
	press(m, "space")
	assert.Equal(t, total-h, m.doc.y)
	viewHas(t, plain(m), fmt.Sprintf("%d-%d of %d", total-h+1, total, total))
	press(m, "home")
	assert.Equal(t, 0, m.doc.y)
	press(m, "b")
	assert.Equal(t, 0, m.doc.y)
	viewHas(t, plain(m), fmt.Sprintf("1-%d of %d", h, total))
}

func TestTUIDoc_RReloadsAndKeepsTheClampedOffset(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(60))
	m := openViewer(t, f, tuiOptions{}, 80, 24)
	press(m, "end")
	before := m.doc.y
	f.docs[tuiDocLink] = []byte(longDoc(60) + "an added line\n")
	settle(m, press(m, "r"))
	assert.Equal(t, before, m.doc.y)
	assert.Equal(t, screenDoc, m.screen)
	press(m, "end")
	viewHas(t, plain(m), "an added line")
	f.docs[tuiDocLink] = []byte(longDoc(5))
	settle(m, press(m, "r"))
	assert.Equal(t, 0, m.doc.y)
	f.docErrs = map[string]error{tuiDocLink: errDocNotFound}
	settle(m, press(m, "r"))
	assert.Equal(t, screenDoc, m.screen)
	viewHas(t, plain(m), "line 5", "Shown as given: file not found: "+tuiDocLink)
}

func TestTUIDoc_SidewaysKeysMoveTheColumnWindowByEightAndClamp(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake("# x\n"), tuiOptions{}, 80, 24)
	m.doc.set(m.doc.md, []string{"", strings.Repeat("0123456789", 12), "short"}, m.doc.width, m.doc.dark)
	assert.Equal(t, 120, m.doc.longest)
	viewHas(t, plain(m), "1-3 of 3 · columns 1-77 of 120")
	press(m, "left")
	assert.Equal(t, 0, m.doc.x)
	press(m, "right")
	assert.Equal(t, 8, m.doc.x)
	viewHas(t, plain(m), "columns 9-85 of 120", "89012345")
	press(m, "l")
	assert.Equal(t, 16, m.doc.x)
	press(m, "h")
	press(m, "h")
	press(m, "h")
	assert.Equal(t, 0, m.doc.x)
	for range 10 {
		press(m, "right")
	}
	assert.Equal(t, 43, m.doc.x)
	viewHas(t, plain(m), "columns 44-120 of 120")
	checkShape(t, plain(m), 80, 24)
}

func TestTUIDoc_SearchFindsStepsAndWraps(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 80, 24)
	press(m, "/")
	require.True(t, m.doc.typing)
	typeText(m, "SERVER")
	press(m, "enter")
	assert.False(t, m.doc.typing)
	matches := len(m.doc.matches)
	require.GreaterOrEqual(t, matches, 3)
	assert.Equal(t, 0, m.doc.cur)
	viewHas(t, plain(m), fmt.Sprintf("search: SERVER (1 of %d matches, esc clears)", matches))
	press(m, "n")
	assert.Equal(t, 1, m.doc.cur)
	press(m, "N")
	press(m, "N")
	assert.Equal(t, matches-1, m.doc.cur)
	press(m, "n")
	assert.Equal(t, 0, m.doc.cur)
	assert.Equal(t, screenDoc, m.screen)
	press(m, "esc")
	assert.Equal(t, screenDoc, m.screen)
	assert.Empty(t, m.doc.query)
	assert.Empty(t, m.doc.matches)
	press(m, "esc")
	assert.Equal(t, screenItem, m.screen)
}

func TestTUIDoc_SearchScrollsToTheMatchAndSaysWhenThereIsNone(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(60)), tuiOptions{}, 80, 24)
	press(m, "/")
	typeText(m, "line 50")
	press(m, "enter")
	viewHas(t, plain(m), "line 50")
	assert.Positive(t, m.doc.y)
	press(m, "/")
	typeText(m, "9")
	viewHas(t, plain(m), "/line 509", "no match")
	assert.Empty(t, m.doc.matches)
	press(m, "backspace")
	press(m, "backspace")
	press(m, "esc")
	assert.False(t, m.doc.typing)
	assert.Empty(t, m.doc.query)
	assert.Equal(t, screenDoc, m.screen)
}

func TestTUIDoc_SearchTypesQAndQuestionMarkAsLetters(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake("# What? quick\n"), tuiOptions{}, 80, 24)
	press(m, "/")
	typeText(m, "?q")
	assert.Equal(t, "?q", m.doc.query)
	assert.Equal(t, screenDoc, m.screen)
	assert.False(t, m.help)
	press(m, "backspace")
	press(m, "backspace")
	press(m, "backspace")
	assert.False(t, m.doc.typing)
}

func TestTUIDoc_SearchHighlightsTheMatchWithColour(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake("# Heading\n\nsome words here\n"), tuiOptions{}, 80, 24)
	before := m.View().Content
	press(m, "/")
	typeText(m, "words")
	press(m, "enter")
	after := m.View().Content
	assert.NotEqual(t, before, after)
	assert.Contains(t, ansi.Strip(after), "some words here")
}

func TestTUIDoc_NAndGAreNotScreenSwitchesInTheViewer(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(60)), tuiOptions{}, 80, 24)
	press(m, "n")
	press(m, "g")
	assert.Equal(t, screenDoc, m.screen)
	press(m, "esc")
	assert.Equal(t, screenItem, m.screen)
	press(m, "n")
	assert.Equal(t, screenNow, m.screen)
}

func TestTUIDoc_EscAndBackspaceGoBackToTheItemWithItsScroll(t *testing.T) {
	t.Parallel()

	for _, back := range []string{"esc", "backspace"} {
		f := docFake(tuiDocSample)
		f.showFn = func(id string) (api.WorkShowResponse, error) {
			return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: strings.Repeat("a long line of notes\n", 30)}}, nil
		}
		m := newTestModel(f, tuiOptions{}, 60, 14)
		settle(m, press(m, "enter"))
		press(m, "pgdown")
		scroll := m.scroll
		require.Positive(t, scroll)
		settle(m, press(m, "enter"))
		require.Equal(t, screenDoc, m.screen)
		settle(m, press(m, back))
		assert.Equal(t, screenItem, m.screen)
		assert.Equal(t, scroll, m.scroll)
		assert.Equal(t, "ut-p3.1", m.item.wait.id)
	}
}

func TestTUIDoc_HelpAndQuitWorkInTheViewer(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 120, 35)
	press(m, "?")
	viewHas(t, plain(m), "Keys", "the next, previous match", "page down")
	press(m, "esc")
	assert.Equal(t, screenDoc, m.screen)
	cmd := press(m, "q")
	require.NotNil(t, cmd)
	_, quit := cmd().(tea.QuitMsg)
	assert.True(t, quit)
}

func TestTUIDoc_TheHeaderAndHintsFollowTheViewer(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 80, 24)
	viewHas(t, plain(m), "demo › Login discovery › ", "› login-plan.md", "j/k", "ctrl-d/u", "g/G", "]n [n", "? help • q quit")
	press(m, "/")
	typeText(m, "rules")
	viewHas(t, plain(m), "/rules", "1 of 1 matches", "⏎ keep", "esc clear")
	press(m, "enter")
	viewHas(t, plain(m), "n N match", "esc clear")
}

func TestTUIDoc_ThePollStopsReadingTheItemInTheViewerAndResumesOnEsc(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	m := openViewer(t, f, tuiOptions{}, 120, 35)
	shows, lists := len(f.shows), f.lists
	tick(m)
	assert.Equal(t, lists+1, f.lists)
	assert.Len(t, f.shows, shows)
	settle(m, press(m, "esc"))
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, lists+2, f.lists)
	assert.Len(t, f.shows, shows+1)
}

func TestTUIDoc_TheViewerStaysOnItsDocumentWhenTheWaitDisappears(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	m := openViewer(t, f, tuiOptions{}, 120, 35)
	before := plain(m)
	gone := tuiFixture()
	dropTask(&gone, "ut-p3.1")
	f.list = gone
	tick(m)
	assert.Equal(t, screenDoc, m.screen)
	assert.Equal(t, strings.Split(before, "\n")[1:], strings.Split(plain(m), "\n")[1:])
	assert.NotContains(t, plain(m), "no longer waits on you")
	settle(m, press(m, "esc"))
	assert.Equal(t, screenNow, m.screen)
	viewHas(t, plain(m), "that item no longer waits on you")
}

func TestTUIDoc_TheViewerKeepsTheWaitCurrentWhileItStaysOpen(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	m := openViewer(t, f, tuiOptions{}, 120, 35)
	changed := tuiFixture()
	editTask(&changed, "ut-p3.1", func(it *api.WorkItem) { it.Title = "A new title for the same wait" })
	f.list = changed
	tick(m)
	assert.Equal(t, screenDoc, m.screen)
	assert.Equal(t, "A new title for the same wait", m.item.wait.title)
	settle(m, press(m, "esc"))
	assert.Equal(t, screenItem, m.screen)
	viewHas(t, plain(m), "A new title for the same wait")
}

func TestTUIDoc_AResizeRendersOnceAndAHeightChangeNotAtAll(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 120, 35)
	assert.Equal(t, 1, m.renders)
	wide := strings.Join(m.doc.lines, "\n")
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	assert.Nil(t, cmd)
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	require.NotNil(t, cmd)
	settle(m, cmd)
	assert.Equal(t, 2, m.renders)
	assert.Equal(t, 70-tuiGutter, m.doc.width, "the doc is rendered for the screen less the gutter")
	assert.NotEqual(t, wide, strings.Join(m.doc.lines, "\n"))
	for _, l := range m.doc.lines {
		assert.LessOrEqual(t, ansi.StringWidth(l), 70-tuiGutter)
	}
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 70, Height: 40})
	assert.Nil(t, cmd)
}

func TestTUIDoc_AStaleRenderIsIgnored(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 120, 35)
	_, first := m.Update(tea.WindowSizeMsg{Width: 90, Height: 35})
	_, second := m.Update(tea.WindowSizeMsg{Width: 70, Height: 35})
	settle(m, second)
	settle(m, first)
	assert.Equal(t, 70-tuiGutter, m.doc.width)
	assert.Equal(t, 2, m.renders)
}

func TestTUIDoc_ALateReplyAfterLeavingIsIgnored(t *testing.T) {
	t.Parallel()

	m := newTestModel(docFake(tuiDocSample), tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	cmd := press(m, "enter")
	press(m, "esc")
	settle(m, cmd)
	assert.Equal(t, screenNow, m.screen)
}

func TestTUIDoc_NoColorGivesNoEscapeCodes(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{noColor: true}, 120, 35)
	press(m, "/")
	typeText(m, "server")
	press(m, "enter")
	view := m.View().Content
	assert.NotContains(t, view, "\x1b[")
	viewHas(t, view, "Login discovery plan", "• The server address", "| Meaning")
}

func TestTUIDoc_TheItemListsTheReadKeyOnlyForAnOpenableLink(t *testing.T) {
	t.Parallel()

	m := newTestModel(docFake(tuiDocSample), tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	assert.Contains(t, plain(m), "⏎ read")
	press(m, "?")
	viewHas(t, plain(m), "read")
	press(m, "esc")

	f := docFake(tuiDocSample)
	setTaskLink(f, "https://example.invalid/plan.md")
	m = newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	assert.NotContains(t, plain(m), "⏎ read")
}

func reSGR(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			end := sgrEnd(s[i:])
			if end == 0 {
				out.WriteString("<BAD ESC>")
				continue
			}
			out.WriteString(s[i : i+end])
			i += end - 1
			continue
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

func TestTUIDoc_VimPagingKeysMoveByPageHalfPageAndEnds(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(200)), tuiOptions{}, 80, 24)
	h, total := m.docHeight(), len(m.doc.lines)
	require.Greater(t, total, 4*h)
	press(m, "ctrl+f")
	assert.Equal(t, h, m.doc.y)
	press(m, "ctrl+f")
	assert.Equal(t, 2*h, m.doc.y)
	press(m, "ctrl+b")
	assert.Equal(t, h, m.doc.y)
	press(m, "ctrl+d")
	assert.Equal(t, h+h/2, m.doc.y)
	press(m, "ctrl+u")
	press(m, "ctrl+u")
	assert.Equal(t, h+h/2-2*(h/2), m.doc.y)
	press(m, "G")
	assert.Equal(t, total-h, m.doc.y)
	press(m, "ctrl+d")
	assert.Equal(t, total-h, m.doc.y, "clamped at the bottom")
	press(m, "g")
	assert.Equal(t, 0, m.doc.y)
	press(m, "ctrl+u")
	assert.Equal(t, 0, m.doc.y, "clamped at the top")
	press(m, "pgdown")
	assert.Equal(t, h, m.doc.y, "PgDn is kept")
	press(m, "pgup")
	assert.Equal(t, 0, m.doc.y, "PgUp is kept")
	assert.Equal(t, screenDoc, m.screen, "g is the top here, not the Goals screen")
}

func TestTUIDoc_GAndCtrlKeysAreTextWhileSearching(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(200)), tuiOptions{}, 80, 24)
	press(m, "/")
	press(m, "g")
	assert.Equal(t, "g", m.doc.query)
	assert.Equal(t, screenDoc, m.screen)
}

func TestTUIDoc_TheHelpListsTheVimKeys(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(200)), tuiOptions{}, 100, 40)
	press(m, "?")
	view := plain(m)
	viewHas(t, view, "ctrl+f", "ctrl+d", "ctrl+u", "g G", "top, bottom")
}

// addNote writes a note on the cursor line the way the editor does: under the quote it opens on.
func addNote(m *tuiModel, f *tuiFake, text string) {
	f.editMsg = tuiEditMsg{text: "> quoted\n\n" + text + "\n"}
	settle(m, press(m, "m"))
}

func cursorRow(m *tuiModel) string {
	for _, l := range strings.Split(plain(m), "\n") {
		if strings.HasPrefix(l, "›") || strings.HasPrefix(l, " ›") {
			return l
		}
	}
	return ""
}

// lineOf is the index of the doc line that reads as text.
func lineOf(t *testing.T, m *tuiModel, text string) int {
	t.Helper()
	for i := range m.doc.lines {
		if m.noteQuote(i) == text {
			return i
		}
	}
	t.Fatalf("no line %q", text)
	return -1
}

// goTo puts the cursor on the doc line that reads as text.
func goTo(t *testing.T, m *tuiModel, text string) {
	t.Helper()
	m.layoutDoc()
	m.doc.c = lineOf(t, m, text)
	m.doc.follow()
}

// cursorIs checks that the cursor row of the screen shows the doc line the cursor is on.
func cursorIs(t *testing.T, m *tuiModel) {
	t.Helper()
	row := cursorRow(m)
	require.NotEmpty(t, row, plain(m))
	got := strings.TrimSpace(string([]rune(row)[tuiGutter:]))
	want := strings.TrimSpace(ansi.Strip(m.doc.lines[m.doc.c]))
	assert.Equal(t, want, got)
}

func TestTUIReader_JAndKMoveTheCursorLineAndItShowsInTheGutter(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(40)), tuiOptions{}, 100, 20)
	assert.Zero(t, m.doc.c)
	cursorIs(t, m)
	press(m, "j")
	press(m, "j")
	assert.Equal(t, 2, m.doc.c)
	cursorIs(t, m)
	press(m, "k")
	assert.Equal(t, 1, m.doc.c)
	press(m, "down")
	assert.Equal(t, 2, m.doc.c)
	for range 40 {
		press(m, "j")
	}
	assert.Equal(t, 42, m.doc.c, "the cursor reaches a line below the first screen and the view follows it")
	assert.LessOrEqual(t, m.doc.c, m.doc.y+m.docHeight()-1)
	assert.GreaterOrEqual(t, m.doc.c, m.doc.y)
	cursorIs(t, m)
	for range 200 {
		press(m, "k")
	}
	assert.Zero(t, m.doc.c)
}

func TestTUIReader_PagingMovesTheViewAndPutsTheCursorOnTheNearestVisibleLine(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		key  string
		view func(m *tuiModel) int
	}{
		{"ctrl+f", func(m *tuiModel) int { return m.docHeight() }},
		{"pgdown", func(m *tuiModel) int { return m.docHeight() }},
		{"space", func(m *tuiModel) int { return m.docHeight() }},
		{"ctrl+d", func(m *tuiModel) int { return m.docHeight() / 2 }},
	} {
		m := openViewer(t, docFake(longDoc(80)), tuiOptions{}, 100, 20)
		press(m, tc.key)
		assert.Equal(t, tc.view(m), m.doc.y, tc.key)
		assert.Equal(t, m.doc.y, m.doc.c, "%s: the cursor was above the screen, so it goes to its first line", tc.key)
		cursorIs(t, m)
	}
	m := openViewer(t, docFake(longDoc(80)), tuiOptions{}, 100, 20)
	for range 5 {
		press(m, "ctrl+f")
	}
	back := m.doc.y
	m.doc.c = back + 3
	press(m, "ctrl+b")
	assert.Equal(t, back-m.docHeight(), m.doc.y)
	assert.Equal(t, m.doc.y+m.doc.span(m.doc.y)-1, m.doc.c, "the cursor was below the screen, so it goes to its last line")
	press(m, "b")
	assert.Equal(t, back-2*m.docHeight(), m.doc.y)
	press(m, "ctrl+u")
	assert.Equal(t, back-2*m.docHeight()-m.docHeight()/2, m.doc.y)
	assert.GreaterOrEqual(t, m.doc.c, m.doc.y)
	press(m, "pgup")
	assert.GreaterOrEqual(t, m.doc.c, m.doc.y)
}

func TestTUIReader_GAndGoToTheEndsWithTheCursor(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(80)), tuiOptions{}, 100, 20)
	press(m, "G")
	assert.Equal(t, len(m.doc.lines)-1, m.doc.c)
	assert.Equal(t, len(m.doc.lines)-m.docHeight(), m.doc.y)
	cursorIs(t, m)
	press(m, "g")
	assert.Zero(t, m.doc.c)
	assert.Zero(t, m.doc.y)
	press(m, "end")
	assert.Equal(t, len(m.doc.lines)-1, m.doc.c)
	press(m, "home")
	assert.Zero(t, m.doc.c)
}

func TestTUIReader_SearchAndNPutTheCursorOnTheMatch(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(80)), tuiOptions{}, 100, 20)
	press(m, "/")
	typeLine(m, "line 55")
	press(m, "enter")
	require.NotEmpty(t, m.doc.matches)
	assert.Equal(t, m.doc.matches[0].line, m.doc.c)
	assert.Equal(t, "line 55", m.noteQuote(m.doc.c))
	assert.Contains(t, cursorRow(m), "line 55")
	press(m, "esc")
	press(m, "/")
	typeLine(m, "line 6")
	press(m, "enter")
	require.Greater(t, len(m.doc.matches), 2)
	first := m.doc.c
	press(m, "n")
	assert.Equal(t, m.doc.matches[m.doc.cur].line, m.doc.c)
	assert.Greater(t, m.doc.c, first)
	cursorIs(t, m)
	press(m, "N")
	assert.Equal(t, first, m.doc.c)
}

func TestTUIReader_TheHeaderIsOneLineWithTheCrumbsAndTheRangeAtTheRight(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(80)), tuiOptions{}, 100, 20)
	lines := strings.Split(plain(m), "\n")
	crumb := lines[1]
	assert.Contains(t, crumb, "login-plan.md")
	assert.True(t, strings.HasSuffix(strings.TrimRight(crumb, " "), "of 160"), crumb)
	assert.Regexp(t, `1-\d+ of 160$`, strings.TrimRight(crumb, " "))
	assert.Contains(t, lines[2], "›", "the doc starts on the line under the header, the cursor on its first line")
	assert.Contains(t, lines[3], "line 1")
	assert.NotContains(t, plain(m), "lines 1-")
	assert.NotContains(t, plain(m), "person:")
	assert.NotContains(t, plain(m), " by ")
	press(m, "ctrl+f")
	assert.Regexp(t, fmt.Sprintf(`%d-%d of 160$`, m.docHeight()+1, 2*m.docHeight()), strings.TrimRight(strings.Split(plain(m), "\n")[1], " "))
}

func TestTUIReader_MOpensTheEditorOnTheQuotedLineAndTheNoteIsWhatIsWrittenUnderIt(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(40))
	m := openViewer(t, f, tuiOptions{editor: "nvim -u NONE"}, 100, 20)
	press(m, "j")
	press(m, "j")
	press(m, "j")
	f.editMsg = tuiEditMsg{text: "> line 2\n\nthe note\nsecond row\n"}
	settle(m, press(m, "m"))
	require.Len(t, f.edits, 1)
	assert.Equal(t, "nvim -u NONE", f.edits[0][0])
	assert.Equal(t, "> line 2\n\n", f.edits[0][1], "the editor opens on the quoted cursor line")
	require.Len(t, m.notes, 1)
	n := m.notes[0]
	assert.Equal(t, "the note\nsecond row", n.text, "the quote is not part of the note")
	assert.Equal(t, 3, n.line)
	assert.Equal(t, "line 2", n.quote)
	assert.Empty(t, m.item.ans.text, "no one-line prompt is involved")
	assert.Equal(t, ansKeys, m.item.ans.mode)
}

func TestTUIReader_TheEditorIsVimWhenNoneIsSetAndAnEmptyOrFailedEditorSavesNothing(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(10))
	m := openViewer(t, f, tuiOptions{}, 100, 20)
	f.editMsg = tuiEditMsg{text: "> line 1\n\n  \n"}
	settle(m, press(m, "m"))
	assert.Equal(t, "vi", f.edits[0][0])
	assert.Empty(t, m.notes)
	assert.Equal(t, "The editor left nothing: no note saved", m.docErr)
	f.editMsg = tuiEditMsg{err: errors.New("boom")}
	settle(m, press(m, "m"))
	assert.Empty(t, m.notes)
	assert.Contains(t, m.docErr, "The editor failed: boom")
	m.Update(tea.PasteMsg{Content: "x"})
	assert.Equal(t, ansKeys, m.item.ans.mode, "there is no one-line note prompt")
}

func TestTUIReader_ANotedLineHasAPencilAndItsNoteTextDimUnderItAndIsNotPartOfTheDoc(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(40))
	m := openViewer(t, f, tuiOptions{}, 100, 20)
	goTo(t, m, "line 2")
	total := len(m.doc.lines)
	before := m.docRange()
	addNote(m, f, "check this carefully")
	lines := strings.Split(plain(m), "\n")
	at := -1
	for i, l := range lines {
		if strings.Contains(l, "✎") && strings.Contains(l, "line 2") {
			at = i
		}
	}
	require.NotEqual(t, -1, at, plain(m))
	assert.Contains(t, []rune(lines[at])[:3], '✎', "the pencil is in the gutter")
	assert.Contains(t, lines[at+1], "✎ check this carefully", "the note text is the row under the line")
	assert.Equal(t, total, len(m.doc.lines))
	assert.Contains(t, m.docRange(), fmt.Sprintf("of %d", total), "the note is not a line of the doc")
	assert.NotEqual(t, before, m.docRange(), "the note takes a row, so one doc line less shows")
	press(m, "/")
	typeLine(m, "carefully")
	assert.Empty(t, m.doc.matches, "the note text is not searched")
	press(m, "esc")
	assert.Equal(t, "line 2", m.noteQuote(m.notes[0].line))
	assert.NotContains(t, strings.Join(m.doc.lines, "\n"), "carefully")
	assert.Contains(t, plain(m), "esc back (1 note kept)")
}

func TestTUIReader_VThenMNotesARangeAndEscLeavesTheMark(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(40))
	m := openViewer(t, f, tuiOptions{}, 100, 20)
	goTo(t, m, "line 1")
	press(m, "V")
	for range 4 {
		press(m, "j")
	}
	assert.True(t, m.doc.visual)
	press(m, "esc")
	assert.False(t, m.doc.visual, "esc leaves the range and stays in the doc")
	assert.Equal(t, screenDoc, m.screen)
	goTo(t, m, "line 1")
	press(m, "V")
	for range 4 {
		press(m, "j")
	}
	f.editMsg = tuiEditMsg{text: "> x\n\nwhole section\n"}
	settle(m, press(m, "m"))
	assert.Equal(t, "> line 1\n> …\n> line 3\n\n", f.edits[0][1], "the editor opens on the first and last line of the range")
	require.Len(t, m.notes, 1)
	n := m.notes[0]
	assert.Equal(t, lineOf(t, m, "line 1"), n.line)
	assert.Equal(t, lineOf(t, m, "line 3"), n.end)
	assert.Equal(t, "whole section", n.text)
	assert.False(t, m.doc.visual)
	assert.Contains(t, m.notesText(), "> line 1\n> …\n> line 3\nwhole section")
}

func TestTUIReader_NextAndPreviousNoteJumpBetweenNotes(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(60))
	m := openViewer(t, f, tuiOptions{}, 100, 20)
	var at []int
	for _, text := range []string{"line 3", "line 15", "line 45"} {
		goTo(t, m, text)
		at = append(at, m.doc.c)
		addNote(m, f, "at "+text)
	}
	m.doc.c, m.doc.y = 0, 0
	chord := func(first string) {
		press(m, first)
		press(m, "n")
	}
	chord("]")
	assert.Equal(t, at[0], m.doc.c)
	chord("]")
	assert.Equal(t, at[1], m.doc.c)
	assert.GreaterOrEqual(t, m.doc.c, m.doc.y, "the view follows")
	assert.Less(t, m.doc.c, m.doc.y+m.doc.span(m.doc.y))
	chord("]")
	assert.Equal(t, at[2], m.doc.c)
	chord("]")
	assert.Equal(t, at[2], m.doc.c, "no more notes below")
	assert.Equal(t, "no more notes that way", m.notice)
	chord("[")
	assert.Equal(t, at[1], m.doc.c)
	chord("[")
	chord("[")
	assert.Equal(t, at[0], m.doc.c)
	chord("[")
	assert.Equal(t, at[0], m.doc.c)
	press(m, "[")
	press(m, "j")
	assert.Equal(t, at[0]+1, m.doc.c, "a key that is not n after [ is read as itself")
}

func TestTUIReader_NotesWorkInADocOpenedFromTheGoalPageAndOnAnItemThatAsksNothing(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	m := openViewer(t, f, tuiOptions{}, 100, 30)
	m.docFrom = screenGoal
	addNote(m, f, "from the goal")
	require.Len(t, m.notes, 1)
	assert.Contains(t, plain(m), " m • ]n [n")

	m = openViewer(t, docFake(tuiDocSample), tuiOptions{}, 100, 30)
	m.item.wait.kind = kindTask
	f = docFake(tuiDocSample)
	m.src = f.source()
	addNote(m, f, "no ask here")
	require.Len(t, m.notes, 1)
	settle(m, press(m, "esc"))
	assert.Contains(t, plain(m), "1 draft note")
}

func TestTUIReader_ADraftIsKeptPerDocAndOnlyTheOpenDocShowsItsNotes(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(20))
	m := openViewer(t, f, tuiOptions{}, 100, 20)
	addNote(m, f, "mine")
	m.notes = append(m.notes, tuiNote{doc: "file:/elsewhere/other.md", name: "other.md", line: 1, end: 1, quote: "q", text: "theirs"})
	assert.Len(t, m.docNotes(), 1)
	assert.NotContains(t, plain(m), "theirs")
	assert.Equal(t, "## login-plan.md\n\n> line 1\nmine\n\n## other.md\n\n> q\ntheirs", m.notesText())
}

func openedAnswer(t *testing.T, f *tuiFake) *tuiModel {
	t.Helper()
	m := openViewer(t, f, tuiOptions{editor: "vi"}, 100, 30)
	f.editMsg = tuiEditMsg{text: "> x\n\nfirst\n"}
	settle(m, press(m, "m"))
	for range 4 {
		press(m, "j")
	}
	f.editMsg = tuiEditMsg{text: "> x\n\nsecond\n"}
	settle(m, press(m, "m"))
	require.Len(t, m.notes, 2)
	settle(m, press(m, "esc"))
	require.Equal(t, screenItem, m.screen)
	return m
}

func TestTUIReader_AAndCOpenTheEditorOnTheWholeDraftAndTheSavedTextIsWhatIsSent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ key, answer, cmd string }{
		{"a", "approved", "utena work approve ut-p3.1 --reason"},
		{"c", "changes", "utena work send-back ut-p3.1 --reason"},
	} {
		f := docFake(longDoc(40))
		f.showFn = func(id string) (api.WorkShowResponse, error) { return closedGate(id, "changes", "x", "owner"), nil }
		m := openedAnswer(t, f)
		q1, q2 := m.notes[0].quote, m.notes[1].quote
		draft := "## login-plan.md\n\n> " + q1 + "\nfirst\n\n> " + q2 + "\nsecond"
		saved := draft + "\n\nand overall: fine\n"
		f.edits = nil
		f.editMsg = tuiEditMsg{text: saved}
		settle(m, press(m, tc.key))
		require.Len(t, f.edits, 1, tc.key)
		assert.Equal(t, [2]string{"vi", draft}, f.edits[0], "%s opens the editor on the whole draft", tc.key)
		require.Equal(t, ansConfirm, m.item.ans.mode)
		assert.Empty(t, f.answers, "nothing is sent before the confirm")
		view := plain(m)
		assert.Contains(t, view, tc.cmd)
		assert.Contains(t, view, "and overall: fine")
		drive(m, press(m, "y"))
		want := strings.TrimSpace(saved)
		require.Len(t, f.answers, 1)
		assert.Equal(t, "ut-p3.1", f.answers[0][0])
		assert.Equal(t, want, f.answers[0][2], "the saved text is sent as it is")
		assert.Empty(t, m.notes, "the notes are sent with the answer")
	}
}

func TestTUIReader_EscKeepsTheDraftNotesAtTheConfirmAndAfterAFailedSendAndAnEmptySendBackIsRefused(t *testing.T) {
	t.Parallel()

	f := docFake(longDoc(40))
	f.answerFn = func(string, string, string) error { return errors.New("boom") }
	m := openedAnswer(t, f)
	f.editMsg = tuiEditMsg{text: "kept text"}
	settle(m, press(m, "a"))
	require.Equal(t, ansConfirm, m.item.ans.mode)
	press(m, "esc")
	assert.Equal(t, ansKeys, m.item.ans.mode)
	assert.Len(t, m.notes, 2, "esc keeps the notes")
	settle(m, press(m, "a"))
	drive(m, press(m, "y"))
	require.Len(t, f.answers, 1)
	assert.Len(t, m.notes, 2, "a failed send keeps the notes")

	m = openedAnswer(t, docFake(longDoc(40)))
	m.src.edit = func(context.Context, string, string) tea.Cmd {
		return func() tea.Msg { return tuiEditMsg{text: "  \n"} }
	}
	settle(m, press(m, "c"))
	assert.Equal(t, ansKeys, m.item.ans.mode)
	assert.Equal(t, "The editor left nothing: write why to send it back", m.item.ans.err)
	assert.Len(t, m.notes, 2)
	settle(m, press(m, "a"))
	assert.Equal(t, ansConfirm, m.item.ans.mode, "a plain approval needs no text")
}

func TestTUIReader_ARenderAtAnotherWidthKeepsTheCursorOnTheSameTextAndTheNoteOnItsLine(t *testing.T) {
	t.Parallel()

	f := docFake(wrappingDoc(12))
	m := openViewer(t, f, tuiOptions{}, 120, 14)
	for i := range m.doc.lines {
		if strings.HasPrefix(m.noteQuote(i), "para4") {
			m.doc.c = i
			m.doc.follow()
			break
		}
	}
	require.True(t, strings.HasPrefix(m.noteQuote(m.doc.c), "para4"))
	addNote(m, f, "stays")
	for _, w := range []int{50, 160, 120} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 14})
		settle(m, m.rerenderCmd())
		assert.True(t, strings.HasPrefix(m.noteQuote(m.doc.c), "para4 word4"), "width %d: the cursor is on %q", w, m.noteQuote(m.doc.c))
		assert.True(t, strings.HasPrefix(m.noteQuote(m.notes[0].line), "para4 word4"), "width %d: the note is on %q", w, m.noteQuote(m.notes[0].line))
		assert.GreaterOrEqual(t, m.doc.c, m.doc.y)
		assert.Less(t, m.doc.c, m.doc.y+m.doc.span(m.doc.y))
	}
}

func wrappingDoc(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "para%d %s\n\n", i, strings.Repeat(fmt.Sprintf("word%d alpha beta gamma delta ", i), 7))
	}
	return b.String()
}

func TestTUIReader_TheFooterAndHelpListTheKeys(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(40)), tuiOptions{}, 140, 40)
	footer := strings.Split(plain(m), "\n")
	last := footer[len(footer)-1]
	viewHas(t, last, "j/k", "ctrl-f/b", "ctrl-d/u", "g/G", "n/N", "m note", "]n [n", "back")
	press(m, "?")
	viewHas(t, plain(m), "note on the cursor line", "mark a range", "next, previous note", "ctrl+f ctrl+b", "ctrl+d ctrl+u", "g G")
	assert.NotContains(t, plain(m), "…", "no key is cut")
}

func TestTUIReader_ViewerWithNotesAndItemWithDraftNotesMatchTheGoldens(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		f := docFake(longDoc(30))
		m := openViewer(t, f, tuiOptions{}, w, h)
		for range 4 {
			press(m, "j")
		}
		addNote(m, f, "why only one")
		for range 4 {
			press(m, "j")
		}
		addNote(m, f, "and this\nover two rows")
		press(m, "k")
		view := plain(m)
		checkShape(t, view, w, h)
		golden(t, fmt.Sprintf("tui_doc_note_%dx%d", w, h), view)

		settle(m, press(m, "esc"))
		item := plain(m)
		checkShape(t, item, w, h)
		golden(t, fmt.Sprintf("tui_item_notes_%dx%d", w, h), item)
	}
}
