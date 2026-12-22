package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// APIKey maps the api_keys table.
type APIKey struct {
	ID         uuid.UUID          `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	AppID      uuid.UUID          `gorm:"column:app_id"`
	Name       string             `gorm:"column:name"`
	KeyPrefix  string             `gorm:"column:key_prefix"`
	KeyHash    []byte             `gorm:"column:key_hash"`
	Scopes     database.TextArray `gorm:"column:scopes;type:text[]"`
	Status     string             `gorm:"column:status;default:ACTIVE"`
	LastUsedAt *time.Time         `gorm:"column:last_used_at"`
	CreatedAt  time.Time          `gorm:"column:created_at;autoCreateTime:false;default:now()"`
	RevokedAt  *time.Time         `gorm:"column:revoked_at"`
}

// TableName returns the api_keys table name.
func (APIKey) TableName() string { return "api_keys" }
