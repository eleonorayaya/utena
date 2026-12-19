package model

import (
	"time"

	"gorm.io/gorm"
)

const (
	GrantEvent      = "event"
	GrantDelegation = "delegation"
	GrantPerson     = "person"
)

// Grant is one right: Principal may do Action on Resource within Scope. A grant copied from another
// names it in Parent, and deleting the parent deletes the copies.
type Grant struct {
	ID        string `gorm:"primaryKey"`
	Principal string
	Resource  string
	Scope     string
	Action    string
	GrantedBy *string
	Parent    *string
	Source    string
	CreatedAt time.Time
}

func (g *Grant) BeforeCreate(*gorm.DB) error {
	if g.ID == "" {
		g.ID = NewID()
	}
	return nil
}
