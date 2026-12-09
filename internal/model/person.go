package model

import (
	"time"

	"gorm.io/gorm"
)

// Person is someone the server has seen sign in: a name, and the login subject when there is one
// (empty in token mode).
type Person struct {
	ID        string `gorm:"primaryKey"`
	Name      string
	Subject   string
	FirstSeen time.Time
	LastSeen  time.Time
}

func (Person) TableName() string { return "people" }

func (p *Person) BeforeCreate(*gorm.DB) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	return nil
}
