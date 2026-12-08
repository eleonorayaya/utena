package main

import (
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

var (
	codeSpan = regexp.MustCompile("`([^`\n]+)`")
	// blockCut ends a command inside a code block: the next command, a pipe, a quote or a closing bracket.
	blockCut = regexp.MustCompile(`[&;|)'"]`)
	utenaAt  = regexp.MustCompile(`(^|[\s;&|('"])utena `)
)

// guideRef is a `utena ...` command of a guide, in a code span or in a code block: the command it names,
// and the tokens after it.
type guideRef struct {
	span  string
	cmd   *cobra.Command
	rest  []string
	pos   int  // offset of the span in the text
	block bool // it is in a code block, not a code span
}

// guideRefs finds every utena command in text, in code spans and in code blocks (fenced, or indented by
// four spaces), and resolves the command it names. A reference that names no command has a nil cmd.
func guideRefs(root *cobra.Command, text string) []guideRef {
	var refs []guideRef
	for _, m := range codeSpan.FindAllStringSubmatchIndex(text, -1) {
		span := text[m[2]:m[3]]
		for _, part := range splitCommands(splitSpan(span)) {
			if ref, ok := resolveRef(root, part, span, m[0], false); ok {
				refs = append(refs, ref)
			}
		}
	}
	fenced, offset := false, 0
	for _, line := range strings.SplitAfter(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			fenced = !fenced
		case fenced || strings.HasPrefix(line, "    "):
			for _, loc := range utenaAt.FindAllStringIndex(line, -1) {
				cmdText := line[loc[0]:]
				cmdText = cmdText[strings.Index(cmdText, "utena"):]
				if cut := blockCut.FindStringIndex(cmdText); cut != nil {
					cmdText = cmdText[:cut[0]]
				}
				if ref, ok := resolveRef(root, splitSpan(strings.TrimSpace(cmdText)), cmdText, offset+loc[0], true); ok {
					refs = append(refs, ref)
				}
			}
		}
		offset += len(line)
	}
	return refs
}

// splitCommands splits tokens on the shell operators that start another command.
func splitCommands(tokens []spanToken) [][]spanToken {
	var parts [][]spanToken
	var cur []spanToken
	for _, t := range tokens {
		if !t.quoted && (t.text == "&&" || t.text == "||" || t.text == ";" || t.text == "|") {
			parts = append(parts, cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	return append(parts, cur)
}

func resolveRef(root *cobra.Command, tokens []spanToken, span string, pos int, block bool) (guideRef, bool) {
	if len(tokens) < 2 || tokens[0].text != "utena" {
		return guideRef{}, false
	}
	var names []string
	i := 1
	for ; i < len(tokens); i++ {
		t := tokens[i]
		if t.quoted || strings.HasPrefix(t.text, "-") || t.text == "" || (t.text[0] >= 'A' && t.text[0] <= 'Z') {
			break
		}
		names = append(names, t.text)
	}
	ref := guideRef{span: span, pos: pos, block: block}
	for _, t := range tokens[i:] {
		ref.rest = append(ref.rest, t.text)
	}
	found, left, err := root.Find(names)
	switch {
	case err != nil:
	case len(left) == 0:
		// A placeholder (capitalised) token right after a group is not a subcommand name: the span names no command.
		placeholderAfterGroup := found != root && len(found.Commands()) > 0 && i < len(tokens) && !tokens[i].quoted && startsUpper(tokens[i].text)
		if !hiddenCommand(found) && !placeholderAfterGroup {
			ref.cmd = found
		}
	case found.CommandPath() == "utena skill show" && len(left) == 1 && skillByArg(left[0]) != nil:
		ref.cmd = found
	}
	return ref, true
}

// hiddenCommand reports whether the command or a parent is hidden: a renamed command kept only as an alias.
func hiddenCommand(c *cobra.Command) bool {
	for ; c != nil; c = c.Parent() {
		if c.Hidden {
			return true
		}
	}
	return false
}

func startsUpper(s string) bool { return s != "" && s[0] >= 'A' && s[0] <= 'Z' }

type spanToken struct {
	text   string
	quoted bool
}

// splitSpan splits a code span on spaces outside single quotes.
func splitSpan(s string) []spanToken {
	var tokens []spanToken
	var cur strings.Builder
	quoted, inQuote, has := false, false, false
	flush := func() {
		if has {
			tokens = append(tokens, spanToken{cur.String(), quoted})
		}
		cur.Reset()
		quoted, has = false, false
	}
	for _, r := range s {
		switch {
		case r == '\'':
			inQuote, quoted, has = !inQuote, true, true
		case r == ' ' && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	flush()
	return tokens
}
