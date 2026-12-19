package bd

import (
	"fmt"
	"strings"
)

var valueFlags = map[string]string{
	"--limit": "limit", "-l": "label", "--label": "label", "-t": "type", "--type": "type", "--status": "status",
	"--assignee": "assignee", "--parent": "parent", "--title": "title", "--reason": "reason", "--deps": "deps",
	"--await-id": "await-id", "--blocks": "blocks", "--metadata": "metadata", "--notes": "notes",
	"--description": "description", "--acceptance": "acceptance", "--id": "id",
}

var boolFlags = map[string]string{
	"--json": "json", "--readonly": "readonly", "--brief": "brief", "--all": "all", "--by-status": "by-status",
	"--silent": "silent", "--include-gates": "include-gates", "--claim": "claim", "--force": "force",
}

type call struct {
	text string
	sub  string
	pos  []string
	opts map[string][]string
	used map[string]bool
}

func refused(args []string) error {
	return fmt.Errorf("%w: %q is not a call the work service answers", ErrDenied, strings.Join(args, " "))
}

func parseCall(args []string) (*call, error) {
	c := &call{text: strings.Join(args, " "), sub: args[0], opts: map[string][]string{}, used: map[string]bool{}}
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		tok := rest[i]
		if tok == "--" {
			c.pos = append(c.pos, rest[i+1:]...)
			break
		}
		if len(tok) < 2 || tok[0] != '-' {
			c.pos = append(c.pos, tok)
			continue
		}
		name, value, hasValue := strings.Cut(tok, "=")
		if key, ok := boolFlags[name]; ok && !hasValue {
			c.opts[key] = append(c.opts[key], "true")
			continue
		}
		key, ok := valueFlags[name]
		if !ok {
			return nil, refused(args)
		}
		if !hasValue {
			i++
			if i >= len(rest) {
				return nil, refused(args)
			}
			value = rest[i]
		}
		c.opts[key] = append(c.opts[key], value)
	}
	return c, nil
}

func (c *call) values(key string) []string {
	c.used[key] = true
	return c.opts[key]
}

func (c *call) str(key string) string {
	vals := c.values(key)
	if len(vals) == 0 {
		return ""
	}
	return vals[len(vals)-1]
}

func (c *call) has(key string) bool { return len(c.values(key)) > 0 }

func (c *call) check(positional int) error {
	if len(c.pos) != positional {
		return c.refuse()
	}
	for key := range c.opts {
		if !c.used[key] {
			return c.refuse()
		}
	}
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func (c *call) refuse() error { return refused(strings.Fields(c.text)) }

func (c *call) accept(keys ...string) {
	for _, k := range keys {
		c.has(k)
	}
}
