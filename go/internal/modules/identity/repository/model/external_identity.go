package model

import (
	"time"

	"github.com/google/uuid"
)

// ExternalIdentity maps the external_identities table.
type ExternalIdentity struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AccountID uuid.UUID `gorm:"column:account_id"`
	Provider  string    `gorm:"column:provider"`
	Issuer    string    `gorm:"column:issuer"`
	Subject   string    `gorm:"column:subject"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime:false;default:now()"`
}

// TableName returns the external_identities table name.
func (ExternalIdentity) TableName() string { return "external_identities" }
