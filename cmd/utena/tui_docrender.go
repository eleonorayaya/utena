package main

import (
	"fmt"
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/charmbracelet/x/ansi"
)

func cleanRendered(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == 0x1b:
			if end := sgrEnd(s[i:]); end > 0 {
				out.WriteString(s[i : i+end])
				i += end
				continue
			}
			i += 1 + oscLen(s[i+1:])
			continue
		case r == '\t' || r == '\n' || !unicode.IsControl(r):
			out.WriteString(s[i : i+n])
		}
		i += n
	}
	return out.String()
}

func sgrEnd(s string) int {
	if len(s) < 3 || s[1] != '[' {
		return 0
	}
	for j := 2; j < len(s); j++ {
		switch c := s[j]; {
		case c >= '0' && c <= '9' || c == ';' || c == ':':
		case c == 'm':
			return j + 1
		default:
			return 0
		}
	}
	return 0
}

func oscLen(s string) int {
	if !strings.HasPrefix(s, "]") {
		return 0
	}
	for j := 1; j < len(s); j++ {
		switch {
		case s[j] == 0x07:
			return j + 1
		case s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\':
			return j + 2
		}
	}
	return len(s)
}

func cleanDoc(b []byte) string {
	s := strings.ToValidUTF8(string(b), "\xef\xbf\xbd")
	s = ansi.Strip(strings.ReplaceAll(s, "\r\n", "\n"))
	var out strings.Builder
	out.Grow(len(s))
	col := 0
	for _, r := range s {
		switch {
		case r == '\n':
			col = 0
			out.WriteRune(r)
		case r == '\t':
			n := 4 - col%4
			out.WriteString(strings.Repeat(" ", n))
			col += n
		case tuiUnsafeRune(r):
		default:
			out.WriteRune(r)
			if r < utf8.RuneSelf {
				col++
			} else {
				col += ansi.StringWidth(string(r))
			}
		}
	}
	return out.String()
}

func trimTail(l string) string {
	end, esc := len(l), false
	for end > 0 {
		if l[end-1] == ' ' {
			end--
			continue
		}
		i := strings.LastIndex(l[:end], "\x1b[")
		if l[end-1] != 'm' || i < 0 || strings.Trim(l[i+2:end-1], "0123456789;:") != "" {
			break
		}
		end, esc = i, true
	}
	if esc {
		return l[:end] + "\x1b[m"
	}
	return l[:end]
}

func tuiPtr[T any](v T) *T { return &v }

func tuiHex(c color.Color) *string {
	if c == nil {
		return nil
	}
	r, g, b, _ := c.RGBA()
	return tuiPtr(fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8))
}

func tuiGlamourStyle(p palette) gansi.StyleConfig {
	text, muted, faint, accent, alt := tuiHex(p.text), tuiHex(p.muted), tuiHex(p.faint), tuiHex(p.accent), tuiHex(p.accentAlt)
	heading := func(prefix string) gansi.StyleBlock {
		return gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Prefix: prefix}}
	}
	h1 := heading(" ")
	h1.Suffix, h1.Underline = " ", tuiPtr(true)
	link := gansi.StylePrimitive{Color: alt, Underline: tuiPtr(true)}
	return gansi.StyleConfig{
		Document:       gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{BlockPrefix: "\n", BlockSuffix: "\n", Color: text}, Margin: tuiPtr(uint(2))},
		BlockQuote:     gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: muted}, Indent: tuiPtr(uint(1)), IndentToken: tuiPtr("│ ")},
		List:           gansi.StyleList{LevelIndent: 2},
		Heading:        gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{BlockSuffix: "\n", Color: accent, Bold: tuiPtr(true)}},
		H1:             h1,
		H2:             heading("## "),
		H3:             heading("### "),
		H4:             heading("#### "),
		H5:             heading("##### "),
		H6:             heading("###### "),
		Strikethrough:  gansi.StylePrimitive{CrossedOut: tuiPtr(true)},
		Emph:           gansi.StylePrimitive{Italic: tuiPtr(true)},
		Strong:         gansi.StylePrimitive{Bold: tuiPtr(true)},
		HorizontalRule: gansi.StylePrimitive{Color: faint, Format: "\n--------\n"},
		Item:           gansi.StylePrimitive{BlockPrefix: "• "},
		Enumeration:    gansi.StylePrimitive{BlockPrefix: ". "},
		Task:           gansi.StyleTask{Ticked: "[✓] ", Unticked: "[ ] "},
		Link:           link,
		LinkText:       link,
		Image:          link,
		ImageText:      gansi.StylePrimitive{Color: muted, Format: "Image: {{.text}} →"},
		Code:           gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Prefix: "\xc2\xa0", Suffix: "\xc2\xa0", Color: muted}},
		CodeBlock:      gansi.StyleCodeBlock{StyleBlock: gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: muted}, Margin: tuiPtr(uint(2))}},
		Table:          gansi.StyleTable{CenterSeparator: tuiPtr("┼"), ColumnSeparator: tuiPtr("│"), RowSeparator: tuiPtr("─")},
	}
}

func renderDoc(md string, width int, p palette) ([]string, error) {
	opts := []glamour.TermRendererOption{glamour.WithWordWrap(width), glamour.WithTableWrap(true)}
	if p.plain {
		opts = append(opts, glamour.WithStandardStyle(styles.NoTTYStyle))
	} else {
		opts = append(opts, glamour.WithStyles(tuiGlamourStyle(p)))
	}
	r, err := glamour.NewTermRenderer(opts...)
	if err != nil {
		return nil, err
	}
	out, err := r.Render(md)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(cleanRendered(out), "\n")
	for i, l := range lines {
		lines[i] = trimTail(l)
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, nil
}

func tuiUnsafeRune(r rune) bool {
	switch {
	case unicode.IsControl(r):
		return true
	case r == 0x061C || r == 0x200E || r == 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}
