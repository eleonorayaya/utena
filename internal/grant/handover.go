package grant

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/work"
)

const (
	PersonPrefix = "person:"
	// StoredOwner is the actor that work written before the hand-over carries.
	StoredOwner = "owner"
)

// Held lists the items that are not closed, with their types, assignees and creators.
type Held interface {
	OpenFull(ctx context.Context) ([]work.Item, error)
}

type Result struct {
	Person  string
	Added   int
	Present int
}

// Person normalises NAME or person:NAME to person:NAME.
func Person(arg string) (string, error) {
	name := strings.TrimPrefix(arg, PersonPrefix)
	if !api.PersonPattern().MatchString(name) {
		return "", apperror.New(apperror.Invalid, fmt.Sprintf("PERSON %q must be NAME or person:NAME, NAME matching %s", arg, api.PersonPattern()))
	}
	return PersonPrefix + name, nil
}

// HandOver gives today's projects, repos, hosts, workspaces, agents and held work to person
// (person:NAME) in one transaction. Each assignee of an item that is not closed gets what assigning it gives
// (workerRows): a goal's lead its three rows. It can be run again: it adds only what is missing. Naming a
// different person after one was handed over is refused (a Conflict) and writes nothing.
func (s *Store) HandOver(ctx context.Context, person string, held Held) (Result, error) {
	items, err := held.OpenFull(ctx)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := Result{Person: person}
	err = s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res = Result{Person: person}
		have, err := principals(tx, model.GrantPerson)
		if err != nil {
			return err
		}
		for _, p := range have {
			if p != person {
				return apperror.New(apperror.Conflict, "already handed over to "+p)
			}
		}
		rows, err := rowsFor(tx, person, items)
		if err != nil {
			return err
		}
		for _, g := range rows {
			added, err := addRoot(tx, g)
			if err != nil {
				return err
			}
			if added {
				res.Added++
			} else {
				res.Present++
			}
		}
		return nil
	})
	return res, err
}

func rowsFor(tx *gorm.DB, person string, items []work.Item) ([]model.Grant, error) {
	var rows []model.Grant
	add := func(source, principal, resource, scope string, actions ...string) {
		for _, action := range actions {
			g := model.Grant{Principal: principal, Resource: resource, Scope: scope, Action: action, Source: source}
			if source != model.GrantPerson {
				by := person
				g.GrantedBy = &by
			}
			rows = append(rows, g)
		}
	}
	for _, resource := range []string{"projects", "repos", "hosts", "workspaces"} {
		add(model.GrantPerson, person, resource, "all", "create")
	}
	event := func(resource, scope string, actions ...string) {
		add(model.GrantEvent, person, resource, scope, actions...)
	}

	var hosts, repos, workspaces []string
	if err := tx.Model(&model.Host{}).Order("name").Pluck("name", &hosts).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&model.Repo{}).Order("name").Pluck("name", &repos).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&model.Workspace{}).Order("name").Pluck("name", &workspaces).Error; err != nil {
		return nil, err
	}
	var projects []string
	if err := tx.Model(&model.Project{}).Order("name").Pluck("name", &projects).Error; err != nil {
		return nil, err
	}
	for i, p := range projects {
		if i > 0 && projects[i-1] == p {
			return nil, apperror.New(apperror.Conflict, fmt.Sprintf("project %s exists on more than one host, so it can't be given a scope of its own; rename one of them first", p))
		}
	}
	var agents []struct{ Workspace, Name string }
	if err := tx.Table("agents").Select("workspaces.name AS workspace, agents.name AS name").
		Joins("JOIN workspaces ON workspaces.id = agents.workspace_id").Order("workspaces.name, agents.name").Scan(&agents).Error; err != nil {
		return nil, err
	}

	for _, h := range hosts {
		event("hosts", h, "manage", "delete", "use")
	}
	for _, r := range repos {
		event("repos", r, "manage", "delete", "use")
	}
	for _, p := range projects {
		event("projects", p, "manage", "delete")
		event("work", p, "manage")
		event("work", p+".*", "create", "manage", "work", "approve")
	}
	for _, w := range workspaces {
		event("workspaces", w, "manage", "delete")
		event("agents", w+".*", "create")
	}
	for _, a := range agents {
		event("agents", a.Workspace+"."+a.Name, "manage", "delete")
	}
	var held []Worker
	for _, it := range items {
		who := it.Assignee
		if who == StoredOwner {
			who = person
		}
		if !strings.HasPrefix(who, PersonPrefix) && !strings.Contains(who, ".") {
			continue
		}
		held = append(held, Worker{ID: it.ID, Assignee: who, Creator: it.Creator, Goal: it.Type == "epic"})
	}
	slices.SortFunc(held, func(a, b Worker) int {
		return cmp.Or(strings.Compare(a.Assignee, b.Assignee), strings.Compare(a.ID, b.ID))
	})
	for _, w := range held {
		for _, g := range workerRows(w) {
			by := person
			g.GrantedBy = &by
			rows = append(rows, g)
		}
	}
	return rows, nil
}
