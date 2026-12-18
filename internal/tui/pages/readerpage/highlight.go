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

// plainUnknown rewrites the opening fence of every code block, in lists and block quotes too, to its trimmed
// language, or to "text" when the language is missing or has no lexer, so glamour does not guess a language
// from the code and the block stays plain.
func plainUnknown(md string) string {
	lines := strings.Split(md, "\n")
	var mark byte
	var size, openLead, openIndent int
	for i, line := range lines {
		lead := containerPrefix(line)
		if mark != 0 && openLead == 0 {
			lead = 0
		}
		indent := len(line[lead:]) - len(strings.TrimLeft(line[lead:], " "))
		body := line[lead+indent:]
		if len(body) < 3 || (body[0] != '`' && body[0] != '~') {
			continue
		}
		n := len(body) - len(strings.TrimLeft(body, string(body[0])))
		if n < 3 {
			continue
		}
		rest := strings.TrimSpace(body[n:])
		if mark != 0 {
			if body[0] == mark && n >= size && rest == "" && indent <= openIndent+3 {
				mark = 0
			}
			continue
		}
		if body[0] == '`' && strings.Contains(rest, "`") {
			continue
		}
		mark, size, openLead, openIndent = body[0], n, lead, indent
		lang, _, _ := strings.Cut(rest, " ")
		lang = strings.Trim(lang, "{}.")
		if lang == "" || lexers.Get(lang) == nil {
			lang = plainLanguage
		}
		lines[i] = line[:lead+indent+n] + lang
	}
	return strings.Join(lines, "\n")
}

// containerPrefix is the length of the block quote markers and list markers that open a line.
func containerPrefix(line string) int {
	i := 0
	for {
		j := i
		for j < len(line) && line[j] == ' ' {
			j++
		}
		switch {
		case j < len(line) && line[j] == '>':
			i = j + 1
		case j+1 < len(line) && strings.IndexByte("-*+", line[j]) >= 0 && line[j+1] == ' ':
			i = j + 2
		default:
			k := j
			for k < len(line) && line[k] >= '0' && line[k] <= '9' {
				k++
			}
			if k > j && k+1 < len(line) && (line[k] == '.' || line[k] == ')') && line[k+1] == ' ' {
				i = k + 2
				continue
			}
			return i
		}
	}
}
