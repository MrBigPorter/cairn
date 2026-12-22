// Package model contains PostgreSQL row models for the identity repository.
// Models hold database columns only: no associations, hooks, or business methods.
package model

import (
	"time"

	"github.com/google/uuid"
)

// App maps the apps table.
type App struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	Code      string    `gorm:"column:code"`
	Name      string    `gorm:"column:name"`
	Status    string    `gorm:"column:status;default:ACTIVE"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime:false;default:now()"`
}

// TableName returns the apps table name.
func (App) TableName() string { return "apps" }
