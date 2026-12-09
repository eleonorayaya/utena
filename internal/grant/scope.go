package grant

import "strings"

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

func Covers(held, wanted string) bool {
	switch {
	case held == ScopeAll, held == wanted:
		return true
	case strings.HasSuffix(held, starSuffix):
		return strings.HasPrefix(wanted, strings.TrimSuffix(held, "*"))
	}
	return false
}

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
