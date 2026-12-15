// Package heading is the title of a section of a page: bold, in the strongest text colour.
package heading

import "github.com/eleonorayaya/utena/internal/tui/theme"

// View is the heading text.
func View(t *theme.Theme, text string) string { return t.Bold(theme.RoleTextStrong).Render(text) }
