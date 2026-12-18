package readerpage

import (
	"strings"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/eleonorayaya/utena/internal/tui/highlight"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

const plainLanguage = "text"

var fenceParser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList)).Parser()

// styleConfig is glamour's built-in style for the theme's mode, with its text, heading, link and code colours taken
// from the theme's roles and no block around the first-level heading.
func styleConfig(t *theme.Theme) ansi.StyleConfig {
	cfg := styles.LightStyleConfig
	if t.Dark() {
		cfg = styles.DarkStyleConfig
	}
	on, off := true, false
	cfg.Document.Color = highlight.Hex(t, theme.RoleText)
	for _, h := range []*ansi.StyleBlock{&cfg.Heading, &cfg.H1, &cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6} {
		h.Color = highlight.Hex(t, theme.RoleHeading)
		h.BackgroundColor = nil
		h.Bold = &on
	}
	cfg.H1.Prefix, cfg.H1.Suffix = "", ""
	cfg.H6.Bold = &off
	cfg.Link.Color = highlight.Hex(t, theme.RoleLink)
	cfg.Link.Underline = &on
	cfg.LinkText.Color = highlight.Hex(t, theme.RoleLink)
	cfg.LinkText.Bold = &on
	cfg.Image.Color = highlight.Hex(t, theme.RoleLink)
	cfg.ImageText.Color = highlight.Hex(t, theme.RoleTextFaint)
	cfg.HorizontalRule.Color = highlight.Hex(t, theme.RoleTextFaint)
	cfg.Code.Color = highlight.Hex(t, theme.RoleCode)
	cfg.Code.BackgroundColor = highlight.Hex(t, theme.RoleBgRaised)
	cfg.CodeBlock.Color = highlight.Hex(t, theme.RoleText)

	cfg.CodeBlock.Chroma = highlight.Chroma(t)
	return cfg
}

// plainUnknown rewrites the info string of every fenced code block to its language trimmed of braces and dots, or to
// "text" when the language is missing or has no lexer, so glamour does not guess a language from the code and the
// block stays plain. The blocks come from goldmark's parse of the document, wherever they sit, and only their info
// strings change.
func plainUnknown(md string) string {
	src := []byte(md)
	type edit struct {
		at, end int
		lang    string
	}
	var edits []edit
	doc := fenceParser.Parse(text.NewReader(src))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		fence, ok := n.(*ast.FencedCodeBlock)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		lang := ""
		if fence.Info != nil {
			lang, _, _ = strings.Cut(string(fence.Info.Segment.Value(src)), " ")
			lang = strings.Trim(lang, "{}.")
		}
		if lang == "" || lexers.Get(lang) == nil {
			lang = plainLanguage
		}
		switch {
		case fence.Info != nil:
			edits = append(edits, edit{fence.Info.Segment.Start, fence.Info.Segment.Stop, lang})
		case fence.Lines().Len() > 0:
			end := fence.Lines().At(0).Start
			for end > 0 && src[end-1] != '\n' {
				end--
			}
			end--
			if end > 0 && src[end-1] == '\r' {
				end--
			}
			edits = append(edits, edit{end, end, lang})
		}
		return ast.WalkContinue, nil
	})
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		src = append(src[:e.at:e.at], append([]byte(e.lang), src[e.end:]...)...)
	}
	return string(src)
}
