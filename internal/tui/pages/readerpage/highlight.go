package readerpage

import (
	"fmt"
	"strings"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

const plainLanguage = "text"

var fenceParser = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.DefinitionList)).Parser()

func hex(t *theme.Theme, r theme.Role) *string {
	cr, cg, cb, _ := t.Color(r).RGBA()
	s := fmt.Sprintf("#%02x%02x%02x", cr>>8, cg>>8, cb>>8)
	return &s
}

func tokenStyle(t *theme.Theme, r theme.Role) ansi.StylePrimitive {
	return ansi.StylePrimitive{Color: hex(t, r)}
}

func italicStyle(t *theme.Theme, r theme.Role) ansi.StylePrimitive {
	on := true
	s := tokenStyle(t, r)
	s.Italic = &on
	return s
}

// styleConfig is glamour's built-in style for the theme's mode, with its text, heading, link and code colours taken
// from the theme's roles and no block around the first-level heading.
func styleConfig(t *theme.Theme) ansi.StyleConfig {
	cfg := styles.LightStyleConfig
	if t.Dark() {
		cfg = styles.DarkStyleConfig
	}
	on, off := true, false
	cfg.Document.Color = hex(t, theme.RoleText)
	for _, h := range []*ansi.StyleBlock{&cfg.Heading, &cfg.H1, &cfg.H2, &cfg.H3, &cfg.H4, &cfg.H5, &cfg.H6} {
		h.Color = hex(t, theme.RoleHeading)
		h.BackgroundColor = nil
		h.Bold = &on
	}
	cfg.H1.Prefix, cfg.H1.Suffix = "", ""
	cfg.H6.Bold = &off
	cfg.Link.Color = hex(t, theme.RoleLink)
	cfg.Link.Underline = &on
	cfg.LinkText.Color = hex(t, theme.RoleLink)
	cfg.LinkText.Bold = &on
	cfg.Image.Color = hex(t, theme.RoleLink)
	cfg.ImageText.Color = hex(t, theme.RoleTextFaint)
	cfg.HorizontalRule.Color = hex(t, theme.RoleTextFaint)
	cfg.Code.Color = hex(t, theme.RoleCode)
	cfg.Code.BackgroundColor = hex(t, theme.RoleBgRaised)
	cfg.CodeBlock.Color = hex(t, theme.RoleText)

	keyword := tokenStyle(t, theme.RoleMark)
	name := tokenStyle(t, theme.RoleLink)
	str := tokenStyle(t, theme.RoleDone)
	number := tokenStyle(t, theme.RoleNeeds)
	comment := italicStyle(t, theme.RoleTextFaint)
	punct := tokenStyle(t, theme.RoleTextSecondary)
	text := tokenStyle(t, theme.RoleText)
	errStyle := tokenStyle(t, theme.RoleError)

	cfg.CodeBlock.Chroma = &ansi.Chroma{
		Text:                text,
		Error:               errStyle,
		Comment:             comment,
		CommentPreproc:      comment,
		Keyword:             keyword,
		KeywordReserved:     keyword,
		KeywordNamespace:    keyword,
		KeywordType:         tokenStyle(t, theme.RoleHeading),
		Operator:            punct,
		Punctuation:         punct,
		Name:                text,
		NameBuiltin:         name,
		NameTag:             keyword,
		NameAttribute:       name,
		NameClass:           tokenStyle(t, theme.RoleHeading),
		NameConstant:        number,
		NameDecorator:       name,
		NameException:       errStyle,
		NameFunction:        name,
		NameOther:           text,
		Literal:             str,
		LiteralNumber:       number,
		LiteralDate:         number,
		LiteralString:       str,
		LiteralStringEscape: number,
		GenericDeleted:      tokenStyle(t, theme.RoleRemoved),
		GenericInserted:     tokenStyle(t, theme.RoleAdded),
		GenericEmph:         italicStyle(t, theme.RoleText),
		GenericStrong:       tokenStyle(t, theme.RoleTextStrong),
		GenericSubheading:   tokenStyle(t, theme.RoleHeading),
	}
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
