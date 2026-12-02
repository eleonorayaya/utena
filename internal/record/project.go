package record

import (
	"time"

	"gorm.io/gorm"
)

type Project struct {
	ID        string `gorm:"primaryKey"`
	Name      string
	HostID    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (p *Project) BeforeCreate(*gorm.DB) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	return nil
}

type ProjectRepo struct {
	ID        string `gorm:"primaryKey"`
	ProjectID string
	RepoID    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (p *ProjectRepo) BeforeCreate(*gorm.DB) error {
	if p.ID == "" {
		p.ID = NewID()
	}
	return nil
}
