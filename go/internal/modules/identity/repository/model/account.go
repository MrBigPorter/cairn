package model

import (
	"time"

	"github.com/google/uuid"
)

// Account maps the accounts table.
type Account struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	Status    string    `gorm:"column:status;default:ACTIVE"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime:false;default:now()"`
}

// TableName returns the accounts table name.
func (Account) TableName() string { return "accounts" }
