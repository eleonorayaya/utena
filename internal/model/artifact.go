package model

import (
	"time"

	"gorm.io/gorm"
)

type Artifact struct {
	ID          string `gorm:"primaryKey"`
	Item        string
	Name        string
	LastVersion int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ArtifactVersion struct {
	ID          string `gorm:"primaryKey"`
	ArtifactID  string
	Version     int
	Size        int64
	ContentType string
	SHA256      string `gorm:"column:sha256"`
	ObjectKey   string
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (v *ArtifactVersion) BeforeCreate(*gorm.DB) error {
	if v.ID == "" {
		v.ID = NewID()
	}
	return nil
}
