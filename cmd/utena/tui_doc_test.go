package main

import (
	"bytes"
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
	viewHas(t, plain(m), "▤ docs/login-plan.md", "⏎ read /work/docs/login-plan.md")
	assert.Empty(t, f.reads)
	settle(m, press(m, "enter"))
	assert.Equal(t, []string{tuiDocLink}, f.reads)
	viewHas(t, plain(m), tuiDocLink+" ──")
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
	viewHas(t, view, "login-plan.md ──")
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
	assert.Equal(t, 2, m.doc.y)
	press(m, "k")
	assert.Equal(t, 1, m.doc.y)
	press(m, "space")
	assert.Equal(t, 1+h, m.doc.y)
	press(m, "b")
	assert.Equal(t, 1, m.doc.y)
	press(m, "pgdown")
	press(m, "pgup")
	assert.Equal(t, 1, m.doc.y)
	press(m, "end")
	assert.Equal(t, total-h, m.doc.y)
	press(m, "down")
	press(m, "space")
	assert.Equal(t, total-h, m.doc.y)
	viewHas(t, plain(m), fmt.Sprintf("lines %d-%d of %d · 100%%", total-h+1, total, total))
	press(m, "home")
	assert.Equal(t, 0, m.doc.y)
	press(m, "b")
	assert.Equal(t, 0, m.doc.y)
	viewHas(t, plain(m), fmt.Sprintf("lines 1-%d of %d", h, total))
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
	viewHas(t, plain(m), "lines 1-3 of 3 · 100% · columns 1-80 of 120")
	press(m, "left")
	assert.Equal(t, 0, m.doc.x)
	press(m, "right")
	assert.Equal(t, 8, m.doc.x)
	viewHas(t, plain(m), "columns 9-88 of 120", "89012345")
	press(m, "l")
	assert.Equal(t, 16, m.doc.x)
	press(m, "h")
	press(m, "h")
	press(m, "h")
	assert.Equal(t, 0, m.doc.x)
	for range 10 {
		press(m, "right")
	}
	assert.Equal(t, 40, m.doc.x)
	viewHas(t, plain(m), "columns 41-120 of 120")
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
	viewHas(t, plain(m), "Keys", "next match", "previous match", "page down")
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
	viewHas(t, plain(m), "Home › Item › login-plan.md", "↑↓ scroll • ←→ sideways • / search • m note • esc back • ? help • q quit")
	press(m, "/")
	typeText(m, "rules")
	viewHas(t, plain(m), "/rules", "1 of 1 matches", "⏎ keep", "esc clear")
	press(m, "enter")
	viewHas(t, plain(m), "n N match", "esc clear")
}

func TestTUIDoc_ATaskFromTheGoalPageGetsTheLongerCrumb(t *testing.T) {
	t.Parallel()

	m := newTestModel(docFake(tuiDocSample), tuiOptions{}, 120, 35)
	m.from = screenGoal
	m.screen = screenDoc
	m.doc = tuiDoc{path: tuiDocLink}
	viewHas(t, plain(m), "Goals › Goal › Item › login-plan.md")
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
	assert.Equal(t, 70, m.doc.width)
	assert.NotEqual(t, wide, strings.Join(m.doc.lines, "\n"))
	for _, l := range m.doc.lines {
		assert.LessOrEqual(t, ansi.StringWidth(l), 70)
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
	assert.Equal(t, 70, m.doc.width)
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
	viewHas(t, view, "ctrl+f", "ctrl+d", "ctrl+u", "g home", "G end")
}

func addNote(m *tuiModel, text string) {
	press(m, "m")
	typeLine(m, text)
	press(m, "enter")
}

func TestTUIReader_MThenTextAddsANoteMarkedOnItsLineAndItSurvivesEscAndBack(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(40)), tuiOptions{}, 100, 20)
	assert.Contains(t, plain(m), "m note")
	press(m, "down")
	press(m, "down")
	addNote(m, "why two")
	require.Equal(t, ansKeys, m.item.ans.mode)
	require.Len(t, m.notes["ut-p3.1"], 1)
	n := m.notes["ut-p3.1"][0]
	assert.Equal(t, "why two", n.text)
	assert.Contains(t, n.quote, "line ")
	assert.Equal(t, n.quote, m.noteQuote(n.line))
	assert.LessOrEqual(t, n.line-m.doc.y, 2, "the note is on the first line with text from the top of the screen")
	view := plain(m)
	assert.Contains(t, view, "esc back (1 note kept)")
	lines := strings.Split(view, "\n")
	assert.Contains(t, lines[2+n.line-m.doc.y], "✎ 1")

	settle(m, press(m, "esc"))
	require.Equal(t, screenItem, m.screen)
	assert.Contains(t, plain(m), "✎ 1 draft note")
	settle(m, press(m, "enter"))
	require.Equal(t, screenDoc, m.screen)
	press(m, "down")
	press(m, "down")
	assert.Contains(t, plain(m), "✎ 1")
}

func TestTUIReader_TheQuoteIsCutToSixtyCharacters(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("abcdefghij ", 12)
	m := openViewer(t, docFake(long), tuiOptions{}, 200, 30)
	addNote(m, "short")
	require.Len(t, m.notes["ut-p3.1"], 1)
	assert.Len(t, []rune(m.notes["ut-p3.1"][0].quote), 60)
}

func TestTUIReader_NotesGoIntoTheAnswerTextAndYSendsExactlyThat(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.showFn = func(id string) (api.WorkShowResponse, error) { return closedGate(id, "changes", "x", "owner"), nil }
	f.docs[tuiDocLink] = []byte(longDoc(40))
	m := openViewer(t, f, tuiOptions{}, 100, 20)
	addNote(m, "first")
	for range 4 {
		press(m, "down")
	}
	addNote(m, "second")
	notes := m.notes["ut-p3.1"]
	require.Len(t, notes, 2)
	assert.Equal(t, "first", notes[0].text)
	assert.Equal(t, "second", notes[1].text)
	q1, q2 := notes[0].quote, notes[1].quote
	assert.NotEqual(t, q1, q2)

	settle(m, press(m, "esc"))
	press(m, "c")
	want := "> " + q1 + "\nfirst\n\n> " + q2 + "\nsecond"
	require.Equal(t, ansText, m.item.ans.mode)
	assert.Equal(t, want, m.item.ans.text)
	assert.Contains(t, plain(m), "> ")
	press(m, "enter")
	require.Equal(t, ansConfirm, m.item.ans.mode)
	assert.Contains(t, plain(m), "utena work send-back ut-p3.1 --reason")
	assert.Empty(t, f.answers)
	drive(m, press(m, "y"))
	assert.Equal(t, [][3]string{{"ut-p3.1", "changes", want}}, f.answers)
	assert.Empty(t, m.notes["ut-p3.1"], "the notes are cleared after the send")
}

func TestTUIReader_AApproveOpensThePromptHoldingTheNotesToo(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 100, 30)
	addNote(m, "one")
	settle(m, press(m, "esc"))
	press(m, "a")
	assert.Equal(t, ansText, m.item.ans.mode)
	assert.True(t, strings.HasSuffix(m.item.ans.text, "\none"), m.item.ans.text)
}

func TestTUIReader_TheNotesAreKeptAfterAFailedSend(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.answerFn = func(string, string, string) error { return errors.New("boom") }
	m := openViewer(t, f, tuiOptions{}, 100, 30)
	addNote(m, "keep me")
	settle(m, press(m, "esc"))
	press(m, "a")
	press(m, "enter")
	drive(m, press(m, "y"))
	require.Len(t, f.answers, 1)
	require.Len(t, m.notes["ut-p3.1"], 1)
	assert.Equal(t, "keep me", m.notes["ut-p3.1"][0].text)
}

func TestTUIReader_MWorksWithEditorUnsetAndEscCancelsAndAnEmptyNoteIsRefused(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 100, 30)
	press(m, "m")
	assert.NotContains(t, plain(m), "ctrl+e")
	press(m, "ctrl+e")
	assert.Equal(t, ansNote, m.item.ans.mode)
	press(m, "enter")
	assert.Equal(t, ansNote, m.item.ans.mode, "an empty note is not added")
	assert.Equal(t, "Write a line first", m.docErr)
	typeLine(m, "q ?")
	assert.Equal(t, "q ?", m.item.ans.text, "q and ? are letters in the prompt")
	press(m, "esc")
	assert.Equal(t, ansKeys, m.item.ans.mode)
	assert.Empty(t, m.notes["ut-p3.1"])
	assert.Equal(t, screenDoc, m.screen)
}

func TestTUIReader_TheEditorWritesTheNoteWhenSet(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.editMsg = tuiEditMsg{text: "from the editor\x1b[31m"}
	m := openViewer(t, f, tuiOptions{editor: "vi"}, 100, 30)
	press(m, "m")
	assert.Contains(t, plain(m), "ctrl+e editor")
	settle(m, press(m, "ctrl+e"))
	press(m, "enter")
	require.Len(t, m.notes["ut-p3.1"], 1)
	assert.NotContains(t, m.notes["ut-p3.1"][0].text, "\x1b")
	assert.Contains(t, m.notes["ut-p3.1"][0].text, "from the editor")
}

func TestTUIReader_APasteIsCleanedAsAnAnswerIs(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(tuiDocSample), tuiOptions{}, 100, 30)
	press(m, "m")
	m.Update(tea.PasteMsg{Content: "a\x1b[31mb\x07c\xe2\x80\xaed"})
	press(m, "enter")
	require.Len(t, m.notes["ut-p3.1"], 1)
	assert.Equal(t, tuiCleanText("a\x1b[31mb\x07c\xe2\x80\xaed"), m.notes["ut-p3.1"][0].text)
	assert.NotContains(t, m.notes["ut-p3.1"][0].text, "\x1b")
	assert.NotContains(t, m.notes["ut-p3.1"][0].text, "\x07")
}

func TestTUIReader_MDoesNothingOnANonSignOffItemOrFromTheGoalPage(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.list.Items[0].Notes = ""
	for _, id := range []string{"ut-p1.1", "ut-p2.1", "ut-p3.1"} {
		editTask(&f.list, id, func(it *api.WorkItem) { it.Done = false })
	}
	m := newTestModel(f, tuiOptions{}, 100, 30)
	press(m, "g")
	press(m, "enter")
	require.Equal(t, screenGoal, m.screen)
	press(m, "down")
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	require.NotEqual(t, kindApproval, m.item.wait.kind)
	m.item.wait.link = tuiDocLink
	settle(m, press(m, "enter"))
	if m.screen == screenDoc {
		press(m, "m")
		assert.Equal(t, ansKeys, m.item.ans.mode)
		assert.NotContains(t, plain(m), "m note")
	}

	m = openViewer(t, docFake(tuiDocSample), tuiOptions{}, 100, 30)
	m.docFrom = screenGoal
	press(m, "m")
	assert.Equal(t, ansKeys, m.item.ans.mode)
	assert.NotContains(t, plain(m), "m note")
}

func TestTUIReader_PagingAndSearchAreUnchanged(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(80)), tuiOptions{}, 100, 30)
	press(m, "G")
	assert.Positive(t, m.doc.y)
	press(m, "g")
	assert.Zero(t, m.doc.y)
	press(m, "ctrl+f")
	assert.Equal(t, m.docHeight(), m.doc.y)
	press(m, "/")
	typeLine(m, "line 7")
	press(m, "enter")
	assert.NotEmpty(t, m.doc.matches)
	assert.Equal(t, ansKeys, m.item.ans.mode)
}

func TestTUIReader_ANoteFollowsItsLineWhenTheDocIsRenderedAgain(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(longDoc(40)), tuiOptions{}, 100, 20)
	for range 7 {
		press(m, "down")
	}
	want := m.noteQuote(m.doc.y)
	require.NotEmpty(t, want)
	addNote(m, "stays")
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 20})
	settle(m, m.rerenderCmd())
	n := m.notes["ut-p3.1"][0]
	assert.Equal(t, want, m.noteQuote(n.line))
}

func wrappingDoc(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "para%d %s\n\n", i, strings.Repeat(fmt.Sprintf("word%d alpha beta gamma delta ", i), 7))
	}
	return b.String()
}

func TestTUIReader_ANoteStaysOnItsParagraphWhenWrappedParagraphsAreRenderedAtAnotherWidth(t *testing.T) {
	t.Parallel()

	m := openViewer(t, docFake(wrappingDoc(12)), tuiOptions{}, 120, 12)
	for i := range m.doc.lines {
		if strings.HasPrefix(m.noteQuote(i), "para4") {
			m.doc.y = i
			break
		}
	}
	require.True(t, strings.HasPrefix(m.noteQuote(m.doc.y), "para4"), m.noteQuote(m.doc.y))
	addNote(m, "stays")

	for _, w := range []int{50, 160, 120} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 12})
		settle(m, m.rerenderCmd())
		n := m.notes["ut-p3.1"][0]
		assert.True(t, strings.HasPrefix(m.noteQuote(n.line), "para4 word4"), "width %d: note on %q", w, m.noteQuote(n.line))
	}
}

func TestTUIReader_ViewerWithANoteAndItemWithDraftNotesMatchTheGoldens(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		m := openViewer(t, docFake(longDoc(30)), tuiOptions{}, w, h)
		for range 4 {
			press(m, "down")
		}
		addNote(m, "why only one")
		for range 4 {
			press(m, "down")
		}
		addNote(m, "and this")
		view := plain(m)
		checkShape(t, view, w, h)
		golden(t, fmt.Sprintf("tui_doc_note_%dx%d", w, h), view)

		press(m, "m")
		typeLine(m, "half typed")
		typing := plain(m)
		checkShape(t, typing, w, h)
		golden(t, fmt.Sprintf("tui_doc_noting_%dx%d", w, h), typing)
		press(m, "esc")

		settle(m, press(m, "esc"))
		item := plain(m)
		checkShape(t, item, w, h)
		golden(t, fmt.Sprintf("tui_item_notes_%dx%d", w, h), item)
	}
}
