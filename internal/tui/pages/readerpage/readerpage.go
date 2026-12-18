// Package readerpage is the page that reads one version of an artifact: the bytes scroll in a viewport, markdown
// rendered by glamour.
package readerpage

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page reads one artifact of one item, at one of its versions: the latest until the person switches.
type Page struct {
	keys    keys
	art     *artifacts.Store
	theme   *theme.Theme
	item    string
	name    string
	version int // 0 until the versions arrive
	started bool
	width   int
	view    viewport.Model
}

// New is the page of the artifact with this name on the item; it reads a and draws with t.
func New(item, name string, a *artifacts.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), art: a, theme: t, item: item, name: name, view: viewport.New()}
}

func (p *Page) Title() string { return p.item + " " + p.name }

func (p *Page) Keys() keymap.KeyMap {
	k := []key.Binding{p.keys.Back, p.keys.Older, p.keys.Newer}
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

func (p *Page) Focused() bool { return false }

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width = msg.Width
		p.view.SetWidth(msg.Width)
		p.view.SetHeight(max(msg.Height-2, 1))
		var cmd tea.Cmd
		if !p.started {
			p.started = true
			*p.art, cmd = p.art.Versions(p.item, p.name)
		}
		p.fill()
		return p, cmd
	case artifacts.VersionsListed, artifacts.BodyRead:
		*p.art, _ = p.art.Update(msg)
		var cmd tea.Cmd
		if v := p.versions(); p.version == 0 && len(v) > 0 {
			cmd = p.show(v[len(v)-1].Version)
		}
		p.fill()
		return p, cmd
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(msg, p.keys.Older):
			return p, p.step(-1)
		case key.Matches(msg, p.keys.Newer):
			return p, p.step(1)
		}
	}
	var cmd tea.Cmd
	p.view, cmd = p.view.Update(msg)
	return p, cmd
}

func (p *Page) versions() []api.Artifact { return p.art.VersionsOf(p.item, p.name).Data }

// step moves to the previous or next version, if there is one.
func (p *Page) step(d int) tea.Cmd {
	v := p.versions()
	i := slices.IndexFunc(v, func(a api.Artifact) bool { return a.Version == p.version }) + d
	if p.version == 0 || i < 0 || i >= len(v) {
		return nil
	}
	cmd := p.show(v[i].Version)
	p.fill()
	return cmd
}

// show makes version n the one on the page and reads it.
func (p *Page) show(n int) tea.Cmd {
	p.version = n
	var cmd tea.Cmd
	*p.art, cmd = p.art.Read(p.item, p.name, n)
	return cmd
}

// fill puts what the page has to show into the viewport, from the top.
func (p *Page) fill() {
	p.view.SetContent(p.text())
	p.view.GotoTop()
}

func (p *Page) text() string {
	if e := p.art.VersionsOf(p.item, p.name); e.Err != nil {
		return "Could not read the versions: " + e.Err.Error()
	}
	if p.version == 0 {
		return "Loading…"
	}
	e := p.art.Body(p.item, p.name, p.version)
	switch {
	case e.Err != nil:
		return "Could not read the version: " + e.Err.Error()
	case e.Loading:
		return "Loading…"
	case !utf8.Valid(e.Data):
		return fmt.Sprintf("Not text (%d bytes).", len(e.Data))
	case p.markdown():
		return p.render(string(e.Data))
	}
	return ansi.Wrap(string(e.Data), p.width, "")
}

func (p *Page) markdown() bool {
	name := strings.ToLower(p.name)
	if strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".markdown") {
		return true
	}
	for _, v := range p.versions() {
		if v.Version == p.version {
			return strings.HasPrefix(v.ContentType, "text/markdown")
		}
	}
	return false
}

// render draws markdown with glamour's built-in style for the theme's mode; images and HTML stay off.
func (p *Page) render(md string) string {
	style := "light"
	switch {
	case p.theme.Plain():
		style = "notty"
	case p.theme.Dark():
		style = "dark"
	}
	r, err := glamour.NewTermRenderer(glamour.WithStandardStyle(style), glamour.WithWordWrap(p.width))
	if err != nil {
		return ansi.Wrap(md, p.width, "")
	}
	out, err := r.Render(md)
	if err != nil {
		return ansi.Wrap(md, p.width, "")
	}
	return strings.Trim(out, "\n")
}

func (p *Page) View() string {
	t := p.theme
	head := p.name
	if v := p.versions(); p.version != 0 {
		head += fmt.Sprintf("  v%d of %d  %d%%", p.version, len(v), int(p.view.ScrollPercent()*100))
	}
	return t.Bold(theme.RoleTextStrong).Render(layout.Fit(head, p.width)) + "\n\n" + p.view.View()
}
