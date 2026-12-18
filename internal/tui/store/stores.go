// Package store holds the stores the frame owns, as one value the frame hands to the root page and the routes.
package store

import (
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
)

// Stores are the frame's stores. A page takes from it only the stores it reads, at construction.
type Stores struct {
	Work      *work.Store
	Artifacts *artifacts.Store
	Projects  *projects.Store
}
