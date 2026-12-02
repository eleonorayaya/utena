package record

import (
	"time"

	"gorm.io/gorm"
)

type Checkout struct {
	ID        string `gorm:"primaryKey"`
	Workspace string
	RepoID    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (c *Checkout) BeforeCreate(*gorm.DB) error {
	if c.ID == "" {
		c.ID = NewID()
	}
	return nil
}
