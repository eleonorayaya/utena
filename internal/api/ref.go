package api

import (
	"regexp"
	"strings"
)

// RefPattern is what a branch name must match to be a checkout's branch or base.
var RefPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)

// ValidRef is whether ref is a branch name utena accepts: RefPattern, with no .., //, /., trailing / or ., and no
// component ending in .lock.
func ValidRef(ref string) bool {
	if !RefPattern.MatchString(ref) {
		return false
	}
	if strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.Contains(ref, "/.") {
		return false
	}
	if strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".") {
		return false
	}
	for _, part := range strings.Split(ref, "/") {
		if strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}
