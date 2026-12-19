package grant

import (
	"slices"
	"strings"
)

const (
	ScopeAll   = "all"
	starSuffix = ".*"
)

type Target struct {
	Name   string
	Within []string
}

func NewTarget(name string, extra ...string) Target {
	t := Target{Name: name}
	for rest := name; ; {
		i := strings.LastIndex(rest, ".")
		if i <= 0 {
			break
		}
		rest = rest[:i]
		t.Within = append(t.Within, rest)
	}
	t.Within = append(t.Within, extra...)
	return t
}

func (t Target) scopes() []string {
	out := []string{ScopeAll, t.Name}
	for _, w := range t.Within {
		out = append(out, w+starSuffix)
	}
	return out
}

// Wanted is the target of a grant to be given: scope wanted is covered by the same scopes that
// cover an item of that name (all, the name, an ancestor's NAME.*, a project's NAME.* for projects),
// and a wanted NAME.* by all, itself and the NAME.* of NAME's ancestors and projects.
func Wanted(wanted string, projects ...string) Target {
	if base, ok := strings.CutSuffix(wanted, starSuffix); ok {
		t := NewTarget(base, projects...)
		t.Name = wanted // NAME.* is held by itself, or by an ancestor's or a project's NAME.*, never through NAME
		return t
	}
	return NewTarget(wanted, projects...)
}

// Covered says whether a grant of scope held covers the target.
func (t Target) Covered(held string) bool { return slices.Contains(t.scopes(), held) }

func validScope(scope string) bool {
	if scope == "" || strings.ContainsAny(scope, " \t\r\n:") {
		return false
	}
	if scope == ScopeAll {
		return true
	}
	body := strings.TrimSuffix(scope, starSuffix)
	return body != "" && !strings.Contains(body, "*")
}
