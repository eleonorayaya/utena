package grant

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/eleonorayaya/utena/internal/apperror"
)

// Mode says what a missing grant does: log only reports it, enforce refuses.
type Mode string

const (
	ModeLog     Mode = "log"
	ModeEnforce Mode = "enforce"
)

// Need is one grant a verb asks of its caller: a resource and an action on a target. Scope is the
// narrowest scope that would allow it, which is what a refusal names.
type Need struct {
	Resource string
	Action   string
	Scope    string
	Target   Target
}

func (n Need) String() string { return n.Resource + ":" + n.Scope + ":" + n.Action }

// WorkNeed is the action on work item id; projects are the projects it belongs to, whose
// "P.*" grants cover it too.
func WorkNeed(action, id string, projects ...string) Need {
	return Need{Resource: resourceWork, Action: action, Scope: id, Target: NewTarget(id, projects...)}
}

// WorkCreateNeed is the right to create a goal in project, by "P" or "P.*".
func WorkCreateNeed(project string) Need {
	return Need{Resource: resourceWork, Action: actionCreate, Scope: project, Target: Target{Name: project, Within: []string{project}}}
}

// WorkCreateUnderNeed is the right to create work under item parent: "parent.*", or any ancestor's or
// project's "X.*". projects are the projects parent belongs to.
func WorkCreateUnderNeed(parent string, projects ...string) Need {
	return WorkUnderNeed(actionCreate, parent, projects...)
}

// WorkUnderNeed is action on everything under item parent: "parent.*", or any ancestor's or
// project's "X.*", never "parent" itself. projects are the projects parent belongs to.
func WorkUnderNeed(action, parent string, projects ...string) Need {
	scope := parent + starSuffix
	return Need{Resource: resourceWork, Action: action, Scope: scope, Target: Wanted(scope, projects...)}
}

// ArtifactDeleteNeed is the right to delete one version of an artifact; only a grant on that
// version (or all) covers it.
func ArtifactDeleteNeed(item, name string, version int) Need {
	scope := fmt.Sprintf("%s/%s@%d", item, name, version)
	return Need{Resource: resourceArtifacts, Action: "delete", Scope: scope, Target: Target{Name: scope}}
}

// Checker answers whether a principal holds the grants a verb needs, and applies the server's mode.
type Checker struct {
	store  *Store
	mode   Mode
	logger *slog.Logger
}

func NewChecker(store *Store, mode Mode, logger *slog.Logger) *Checker {
	return &Checker{store: store, mode: mode, logger: logger}
}

func (c *Checker) Mode() Mode { return c.mode }

func (c *Checker) Holds(ctx context.Context, who string, n Need) (bool, error) {
	return c.store.Holds(ctx, who, n.Resource, n.Action, n.Target)
}

// NeedsProject says whether who holds a "X.*" grant for the resource and action of any of needs where
// X is not one of the item's own ancestors: only then can the item's project change the answer.
func (c *Checker) NeedsProject(ctx context.Context, who string, needs ...Need) (bool, error) {
	for _, n := range needs {
		scopes, err := c.store.starScopes(ctx, who, n.Resource, n.Action)
		if err != nil {
			return false, err
		}
		for _, sc := range scopes {
			if !slices.Contains(n.Target.scopes(), sc) {
				return true, nil
			}
		}
	}
	return false, nil
}

// Missing is the first of needs that who does not hold, or nil.
func (c *Checker) Missing(ctx context.Context, who string, needs ...Need) (*Need, error) {
	for _, n := range needs {
		ok, err := c.Holds(ctx, who, n)
		if err != nil {
			return nil, err
		}
		if !ok {
			return &n, nil
		}
	}
	return nil, nil
}

// Require is the one place a missing grant is decided. In enforce it returns a Forbidden naming the
// first need missing. In log it logs "permission would be refused" and returns nil, so the request
// goes on as it would without the check; a failure to look the grants up is logged and ignored too.
// kind and id name what the verb acts on ("work", "ut-1.2").
func (c *Checker) Require(ctx context.Context, who, verb, kind, id string, needs ...Need) error {
	missing, err := c.Missing(ctx, who, needs...)
	if err != nil {
		if c.mode == ModeEnforce {
			return err
		}
		c.logger.WarnContext(ctx, "permission check failed", "who", who, "verb", verb, "item", id, "error", err)
		return nil
	}
	if missing == nil {
		return nil
	}
	return c.refuse(ctx, who, verb, kind, id, "needs "+missing.String(), missing.String())
}

// Refuse is a refusal that no grant lifts: in enforce a Forbidden with hint, in log a logged line.
func (c *Checker) Refuse(ctx context.Context, who, verb, kind, id, hint string) error {
	return c.refuse(ctx, who, verb, kind, id, hint, hint)
}

func (c *Checker) refuse(ctx context.Context, who, verb, kind, id, reason, needs string) error {
	if c.mode != ModeEnforce {
		c.logger.WarnContext(ctx, "permission would be refused", "who", who, "verb", verb, "item", id, "needs", needs)
		return nil
	}
	subject := kind
	if id != "" {
		subject += " " + id
	}
	return apperror.New(apperror.Forbidden, fmt.Sprintf("%s may not %s %s: %s", who, verb, subject, reason))
}

// Projects lists the names of all projects.
func (s *Store) Projects(ctx context.Context) ([]string, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []string
	err := s.db.Gorm().WithContext(ctx).Table("projects").Distinct().Order("name").Pluck("name", &out).Error
	return out, err
}
