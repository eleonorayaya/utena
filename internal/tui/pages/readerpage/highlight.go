package readerpage

import (
	"fmt"
	"strings"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

const plainLanguage = "text"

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

// styleConfig is glamour's built-in style for the theme's mode, with the code colours taken from the theme's roles.
func styleConfig(t *theme.Theme) ansi.StyleConfig {
	cfg := styles.LightStyleConfig
	if t.Dark() {
		cfg = styles.DarkStyleConfig
	}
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

// plainUnknown rewrites the opening fence of every code block whose language is missing or has no lexer to
// "text", so glamour does not guess a language from the code and the block stays plain.
func plainUnknown(md string) string {
	lines := strings.Split(md, "\n")
	var mark byte
	var size int
	for i, line := range lines {
		body := strings.TrimLeft(line, " ")
		if len(line)-len(body) > 3 || len(body) < 3 || (body[0] != '`' && body[0] != '~') {
			continue
		}
		n := len(body) - len(strings.TrimLeft(body, string(body[0])))
		if n < 3 {
			continue
		}
		rest := strings.TrimSpace(body[n:])
		if mark != 0 {
			if body[0] == mark && n >= size && rest == "" {
				mark = 0
			}
			continue
		}
		if body[0] == '`' && strings.Contains(rest, "`") {
			continue
		}
		mark, size = body[0], n
		lang, _, _ := strings.Cut(rest, " ")
		lang = strings.Trim(lang, "{}.")
		if lang == "" || lexers.Get(lang) == nil {
			lines[i] = line[:len(line)-len(body)+n] + plainLanguage
		}
	}
	return strings.Join(lines, "\n")
}
