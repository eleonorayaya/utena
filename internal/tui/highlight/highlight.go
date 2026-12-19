// Package highlight maps the tokens of chroma's lexers to theme roles. It is the one place that says which role
// colours a keyword, a string or a comment, for the markdown reader's code blocks and the diff page's lines.
package highlight

import (
	"fmt"
	"strings"
	"sync"

	"charm.land/glamour/v2/ansi"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

type style struct {
	role   theme.Role
	italic bool
}

// styles is the role of each token type; a type not listed takes the one of its sub-category, then its category,
// then plain text.
var styles = map[chroma.TokenType]style{
	chroma.Text:                {role: theme.RoleText},
	chroma.Error:               {role: theme.RoleText},
	chroma.Comment:             {theme.RoleTextFaint, true},
	chroma.CommentPreproc:      {theme.RoleTextFaint, true},
	chroma.Keyword:             {role: theme.RoleMark},
	chroma.KeywordReserved:     {role: theme.RoleMark},
	chroma.KeywordNamespace:    {role: theme.RoleMark},
	chroma.KeywordType:         {role: theme.RoleSynType},
	chroma.Operator:            {role: theme.RoleTextSecondary},
	chroma.Punctuation:         {role: theme.RoleTextSecondary},
	chroma.Name:                {role: theme.RoleText},
	chroma.NameBuiltin:         {role: theme.RoleLink},
	chroma.NameTag:             {role: theme.RoleMark},
	chroma.NameAttribute:       {role: theme.RoleSynType},
	chroma.NameClass:           {role: theme.RoleSynType},
	chroma.NameConstant:        {role: theme.RoleSynNumber},
	chroma.NameDecorator:       {role: theme.RoleLink},
	chroma.NameException:       {role: theme.RoleSynType},
	chroma.NameFunction:        {role: theme.RoleLink},
	chroma.NameOther:           {role: theme.RoleText},
	chroma.Literal:             {role: theme.RoleSynString},
	chroma.LiteralNumber:       {role: theme.RoleSynNumber},
	chroma.LiteralDate:         {role: theme.RoleSynNumber},
	chroma.LiteralString:       {role: theme.RoleSynString},
	chroma.LiteralStringEscape: {role: theme.RoleSynNumber},
	chroma.GenericDeleted:      {role: theme.RoleRemoved},
	chroma.GenericInserted:     {role: theme.RoleAdded},
	chroma.GenericEmph:         {theme.RoleText, true},
	chroma.GenericStrong:       {role: theme.RoleTextStrong},
	chroma.GenericSubheading:   {role: theme.RoleHeading},
}

func of(tt chroma.TokenType) style {
	for _, k := range []chroma.TokenType{tt, tt.SubCategory(), tt.Category()} {
		if s, ok := styles[k]; ok {
			return s
		}
	}
	return styles[chroma.Text]
}

// Hex is the colour of a role as "#rrggbb".
func Hex(t *theme.Theme, r theme.Role) *string {
	cr, cg, cb, _ := t.Color(r).RGBA()
	s := fmt.Sprintf("#%02x%02x%02x", cr>>8, cg>>8, cb>>8)
	return &s
}

// Chroma is the styles of glamour's code blocks: each token type in the colour of its role.
func Chroma(t *theme.Theme) *ansi.Chroma {
	p := func(tt chroma.TokenType) ansi.StylePrimitive {
		s := of(tt)
		out := ansi.StylePrimitive{Color: Hex(t, s.role)}
		if s.italic {
			on := true
			out.Italic = &on
		}
		return out
	}
	return &ansi.Chroma{
		Text: p(chroma.Text), Error: p(chroma.Error), Comment: p(chroma.Comment), CommentPreproc: p(chroma.CommentPreproc),
		Keyword: p(chroma.Keyword), KeywordReserved: p(chroma.KeywordReserved), KeywordNamespace: p(chroma.KeywordNamespace),
		KeywordType: p(chroma.KeywordType), Operator: p(chroma.Operator), Punctuation: p(chroma.Punctuation),
		Name: p(chroma.Name), NameBuiltin: p(chroma.NameBuiltin), NameTag: p(chroma.NameTag), NameAttribute: p(chroma.NameAttribute),
		NameClass: p(chroma.NameClass), NameConstant: p(chroma.NameConstant), NameDecorator: p(chroma.NameDecorator),
		NameException: p(chroma.NameException), NameFunction: p(chroma.NameFunction), NameOther: p(chroma.NameOther),
		Literal: p(chroma.Literal), LiteralNumber: p(chroma.LiteralNumber), LiteralDate: p(chroma.LiteralDate),
		LiteralString: p(chroma.LiteralString), LiteralStringEscape: p(chroma.LiteralStringEscape),
		GenericDeleted: p(chroma.GenericDeleted), GenericInserted: p(chroma.GenericInserted), GenericEmph: p(chroma.GenericEmph),
		GenericStrong: p(chroma.GenericStrong), GenericSubheading: p(chroma.GenericSubheading),
	}
}

// Span is a run of a line in one role.
type Span struct {
	Text   string
	Role   theme.Role
	Italic bool
}

// lexerOf caches the lexer of each file name: matching a name walks the globs of every lexer, which costs more than
// lexing a line.
var lexerOf sync.Map // file name → chroma.Lexer, nil when there is none

func lexer(file string) chroma.Lexer {
	if v, ok := lexerOf.Load(file); ok {
		lx, _ := v.(chroma.Lexer)
		return lx
	}
	lx := lexers.Match(file)
	lexerOf.Store(file, lx)
	return lx
}

// Line cuts one line of the file into spans by the lexer for the file's name. A line is lexed on its own, so a
// token that continues from the line before (a block comment) is not seen. A file with no lexer is one span of text.
func Line(file, text string) []Span {
	plain := []Span{{Text: text, Role: theme.RoleText}}
	lx := lexer(file)
	if lx == nil || text == "" {
		return plain
	}
	it, err := lx.Tokenise(nil, text)
	if err != nil {
		return plain
	}
	var out []Span
	for _, tok := range it.Tokens() {
		if s := of(tok.Type); tok.Value != "" {
			out = append(out, Span{strings.TrimSuffix(tok.Value, "\n"), s.role, s.italic})
		}
	}
	return out
}
