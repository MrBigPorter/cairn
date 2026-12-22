package model

import (
	"time"

	"github.com/google/uuid"
)

// AppIdentitySource maps the app_identity_sources table.
type AppIdentitySource struct {
	AppID     uuid.UUID `gorm:"column:app_id"`
	Provider  string    `gorm:"column:provider"`
	Issuer    string    `gorm:"column:issuer"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
}

// TableName returns the app_identity_sources table name.
func (AppIdentitySource) TableName() string { return "app_identity_sources" }
